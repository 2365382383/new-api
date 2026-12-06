package model

import (
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestHasEnabledAbilityWithChannelDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			dsn := os.Getenv("TEST_" + strings.ToUpper(dialect) + "_DSN")
			if dialect != "sqlite" && dsn == "" {
				t.Skip("database DSN not configured")
			}
			db := openSensitiveWordMatrixDB(t, dialect, dsn)
			withSensitiveWordMatrixDB(t, db, common.DatabaseType(dialect))
			require.NoError(t, db.AutoMigrate(&Ability{}, &Channel{}))
			require.NoError(t, db.Create(&[]Channel{
				{Id: 1, Status: common.ChannelStatusEnabled},
				{Id: 2, Status: common.ChannelStatusManuallyDisabled},
			}).Error)
			require.NoError(t, db.Create(&[]Ability{
				{Group: "image", Model: "image-model", ChannelId: 1, Enabled: true},
				{Group: "disabled-channel", Model: "image-model", ChannelId: 2, Enabled: true},
				{Group: "disabled-ability", Model: "image-model", ChannelId: 1, Enabled: false},
			}).Error)
			for _, test := range []struct {
				model  string
				groups []string
				want   bool
			}{
				{"image-model", []string{"other", "image"}, true},
				{"image-model", []string{"other", "IMAGE"}, false},
				{"IMAGE-MODEL", []string{"image"}, false},
				{"image-model", []string{"disabled-channel", "disabled-ability"}, false},
			} {
				available, err := HasEnabledAbilityWithChannel(test.model, test.groups)
				require.NoError(t, err)
				require.Equal(t, test.want, available, "%s in %v", test.model, test.groups)
			}
		})
	}
}
