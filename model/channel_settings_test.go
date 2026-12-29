package model

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	filterdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestChannelValidateSettingsRejectsInvalidHTTPTransport(t *testing.T) {
	tests := []struct {
		name    string
		setting dto.ChannelSettings
		wantErr string
	}{
		{
			name:    "auto with shards is valid",
			setting: dto.ChannelSettings{HTTPProtocol: "auto", HTTP2ConnectionShards: 4},
		},
		{
			name:    "http1 with shards greater than one rejected",
			setting: dto.ChannelSettings{HTTPProtocol: "http1", HTTP2ConnectionShards: 2},
			wantErr: "http2_connection_shards",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			channel := &Channel{}
			channel.SetSetting(tt.setting)
			err := channel.ValidateSettings()
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestAdvancedCustomChannelRequiresModelListRouteOnlyWhenUpdateChecksEnabled(t *testing.T) {
	inferenceRoute := dto.AdvancedCustomRoute{
		IncomingPath: "/v1/chat/completions",
		UpstreamPath: "/v1/chat/completions",
		Converter:    "none",
	}

	tests := []struct {
		name          string
		checksEnabled bool
		routes        []dto.AdvancedCustomRoute
		wantErr       string
	}{
		{
			name:   "legacy channel without discovery route remains valid",
			routes: []dto.AdvancedCustomRoute{inferenceRoute},
		},
		{
			name:          "enabled checks require discovery route",
			checksEnabled: true,
			routes:        []dto.AdvancedCustomRoute{inferenceRoute},
			wantErr:       dto.AdvancedCustomModelListPath,
		},
		{
			name:          "enabled checks accept discovery route",
			checksEnabled: true,
			routes: []dto.AdvancedCustomRoute{
				inferenceRoute,
				{
					IncomingPath: dto.AdvancedCustomModelListPath,
					UpstreamPath: dto.AdvancedCustomModelListPath,
					Converter:    "none",
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			channel := &Channel{Type: constant.ChannelTypeAdvancedCustom}
			channel.SetOtherSettings(dto.ChannelOtherSettings{
				UpstreamModelUpdateCheckEnabled: tt.checksEnabled,
				AdvancedCustom: &dto.AdvancedCustomConfig{
					Routes: tt.routes,
				},
			})

			err := channel.ValidateSettings()
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestInferencePresetSettingsAndDatabaseRoundTrip(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(filepath.Join(t.TempDir(), "presets.db"))
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN is not configured")
				}
				driver = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
			table := db.Table("inference_preset_channels").Session(&gorm.Session{})
			require.NoError(t, table.AutoMigrate(&Channel{}))
			t.Cleanup(func() { require.NoError(t, db.Migrator().DropTable("inference_preset_channels")) })
			var version string
			if dialect == "sqlite" {
				require.NoError(t, db.Raw("select sqlite_version()").Scan(&version).Error)
			} else {
				require.NoError(t, db.Raw("select version()").Scan(&version).Error)
			}
			t.Logf("%s version: %s", dialect, version)
			for _, channelType := range []int{constant.ChannelTypeVLLM, constant.ChannelTypeSGLang} {
				t.Run(fmt.Sprint(channelType), func(t *testing.T) {
					channel := &Channel{Type: channelType, Key: "EMPTY", Name: "inference", Status: common.ChannelStatusEnabled}
					require.NoError(t, channel.ValidateSettings())
					require.NotNil(t, channel.GetOtherSettings().AdvancedCustom)
					require.NoError(t, table.Create(channel).Error)
					for range 2 {
						var loaded Channel
						require.NoError(t, table.First(&loaded, channel.Id).Error)
						assert.Equal(t, channelType, loaded.Type)
						assert.Empty(t, loaded.OtherSettings)
						defaults := loaded.GetOtherSettings().AdvancedCustom
						require.NotNil(t, defaults)
						assert.True(t, defaults.SupportsPath("/v1/messages"))
						assert.Empty(t, loaded.OtherSettings, "reading defaults must not rewrite saved settings")
						defaults.Routes[0].UpstreamPath = "/changed-locally"
						assert.Equal(t, "/v1/chat/completions", loaded.GetOtherSettings().AdvancedCustom.Routes[0].UpstreamPath)
					}
					settings := dto.ChannelOtherSettings{AdvancedCustom: &dto.AdvancedCustomConfig{Routes: []dto.AdvancedCustomRoute{{IncomingPath: "/v1/chat/completions", UpstreamPath: "/custom/chat", Models: []string{"allowed"}, Auth: &dto.AdvancedCustomRouteAuth{Type: "none"}}}}}
					channel.SetOtherSettings(settings)
					require.NoError(t, channel.ValidateSettings())
					require.NoError(t, table.Save(channel).Error)
					for range 2 {
						var loaded Channel
						require.NoError(t, table.First(&loaded, channel.Id).Error)
						actual := loaded.GetOtherSettings().AdvancedCustom
						require.Equal(t, common.GetAdvancedCustomPreset(channelType), actual, "named channels must ignore editable advanced_custom overrides")
						assert.Equal(t, channel.OtherSettings, loaded.OtherSettings)
						for _, tc := range []struct {
							path, model string
							allowed     bool
						}{
							{"/v1/chat/completions", "allowed", true},
							{"/v1/chat/completions", "other", true},
							{"/v1/messages", "allowed", true},
							{"/v1/images/generations", "allowed", false},
						} {
							ok, _ := ChannelSatisfiesFilters(&loaded, tc.model, []filterdto.ChannelFilter{{Kind: filterdto.FilterRequestPath, RequestPath: tc.path}})
							assert.Equal(t, tc.allowed, ok)
						}
						endpoints := getPricingEndpointTypesForAbility(AbilityWithChannel{ChannelType: channelType, Ability: Ability{Model: "allowed", ChannelId: loaded.Id}}, map[int]*dto.AdvancedCustomConfig{loaded.Id: actual})
						expectedEndpoints := []constant.EndpointType{constant.EndpointTypeOpenAI, constant.EndpointTypeOpenAIResponse, constant.EndpointTypeAnthropic, constant.EndpointTypeEmbeddings}
						if channelType == constant.ChannelTypeSGLang {
							expectedEndpoints = append(expectedEndpoints, constant.EndpointTypeJinaRerank)
						}
						assert.ElementsMatch(t, expectedEndpoints, endpoints)
					}
				})
			}
		})
	}
}

func TestClaudeSignatureCaptureChannelMigration(t *testing.T) {
	type legacyChannel struct {
		Id                 int
		Type               int
		Key                string `gorm:"not null"`
		Name               string
		OtherSettings      string `gorm:"column:settings"`
		SignatureRecording bool   `gorm:"column:claude_signature_recording"`
		SignatureBindingID int64  `gorm:"column:claude_signature_binding_id"`
		SignatureVersion   int64  `gorm:"column:claude_signature_version"`
	}
	for _, dialect := range []struct {
		name string
		kind common.DatabaseType
	}{{"sqlite", common.DatabaseTypeSQLite}, {"mysql", common.DatabaseTypeMySQL}, {"postgres", common.DatabaseTypePostgreSQL}} {
		t.Run(dialect.name, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect.name {
			case "sqlite":
				driver = sqlite.Open(filepath.Join(t.TempDir(), "capture.db"))
			case "mysql":
				if dsn := os.Getenv("TEST_MYSQL_DSN"); dsn != "" {
					driver = mysql.Open(dsn)
				}
			case "postgres":
				if dsn := os.Getenv("TEST_POSTGRES_DSN"); dsn != "" {
					driver = postgres.Open(dsn)
				}
			}
			if driver == nil {
				t.Skip("test database is not configured")
			}
			for _, mode := range []string{"fresh", "upgrade"} {
				t.Run(mode, func(t *testing.T) {
					prefix := fmt.Sprintf("sig_%s_%d_", mode, time.Now().UnixNano())
					db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: prefix}})
					require.NoError(t, err)
					sqlDB, err := db.DB()
					require.NoError(t, err)
					t.Cleanup(func() { _ = sqlDB.Close() })
					t.Cleanup(func() { require.NoError(t, db.Migrator().DropTable(&Channel{})) })
					oldDB, oldKind := DB, common.MainDatabaseType()
					DB = db
					common.SetMainDatabaseType(dialect.kind)
					t.Cleanup(func() { DB = oldDB; common.SetMainDatabaseType(oldKind) })
					var channel Channel
					if mode == "upgrade" {
						table := db.Table(prefix + "channels")
						require.NoError(t, table.AutoMigrate(&legacyChannel{}))
						require.NoError(t, table.Create(&legacyChannel{
							Id: 7, Type: constant.ChannelTypeSub2API, Key: "test", Name: "legacy", OtherSettings: `{}`,
							SignatureRecording: true, SignatureBindingID: 11, SignatureVersion: 1,
						}).Error)
					}
					require.NoError(t, db.AutoMigrate(&Channel{}))
					if mode == "fresh" {
						require.NoError(t, db.Create(&Channel{Id: 7, Type: constant.ChannelTypeSub2API, Key: "test", Name: "new"}).Error)
					}
					require.NoError(t, db.First(&channel, 7).Error)
					if mode == "upgrade" {
						assert.Equal(t, ClaudeSignatureCapture{Recording: true, BindingID: 11, Version: 1}, channel.ClaudeSignatureCapture)
					} else {
						assert.Equal(t, ClaudeSignatureCapture{}, channel.ClaudeSignatureCapture)
					}
					config := ClaudeSignatureCapture{Recording: true, CheckV2Freshness: true, BindingID: 11, Version: 2}
					require.NoError(t, UpdateClaudeSignatureCapture(t.Context(), 7, config))
					require.NoError(t, UpdateClaudeSignatureCapture(t.Context(), 7, config))
					require.NoError(t, db.Model(&Channel{}).Where("id=?", 7).Updates(Channel{Name: "edited", OtherSettings: `{"normal_edit":true}`}).Error)
					require.NoError(t, db.AutoMigrate(&Channel{}))
					require.NoError(t, db.First(&channel, 7).Error)
					assert.Equal(t, config, channel.ClaudeSignatureCapture)
					assert.Equal(t, "edited", channel.Name)
					assert.Equal(t, `{"normal_edit":true}`, channel.OtherSettings)
					assert.Error(t, UpdateClaudeSignatureCapture(t.Context(), 7, ClaudeSignatureCapture{Recording: true, BindingID: 11, Version: 2}))
					config.CheckV2Freshness, config.Version = false, 3
					require.NoError(t, UpdateClaudeSignatureCapture(t.Context(), 7, config))
					require.NoError(t, db.First(&channel, 7).Error)
					assert.Equal(t, config, channel.ClaudeSignatureCapture)
				})
			}
		})
	}
}
