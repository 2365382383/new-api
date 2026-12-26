package service

import (
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

func ResolveCapabilityMetadata(name string) (*model.Model, error) {
	routingName := ratio_setting.RoutingMatchModelName(name)
	names := []string{name}
	if routingName != "" && routingName != name {
		names = append(names, routingName)
	}
	metadata, err := model.GetResolvedModelMetadata(names)
	if err != nil {
		return nil, err
	}
	if exact := metadata[name]; exact != nil {
		return exact, nil
	}
	return metadata[routingName], nil
}
