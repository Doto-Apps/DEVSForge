// Package shared provides shared data structures and types for simulator components.
package shared

import "devsforge-shared/enum"

type CodeLanguage string

type RunnableModelPort struct {
	ID   string                  `json:"id" validate:"required"`
	Name string                  `json:"name" validate:"required"`
	Type enum.ModelPortDirection `json:"type" validate:"required"`
}

type RunnableModelConnection struct {
	From ModelLink `json:"from" validate:"required"`
	To   ModelLink `json:"to" validate:"required"`
}

type ModelLink struct {
	ID   string `json:"id" validate:"required"`
	Port string `json:"port" validate:"required"`
}

type ParameterType string

const (
	ParameterTypeInt    ParameterType = "int"
	ParameterTypeFloat  ParameterType = "float"
	ParameterTypeBool   ParameterType = "bool"
	ParameterTypeString ParameterType = "string"
	ParameterTypeObject ParameterType = "object"
)

type RunnableModelParameter struct {
	Name        string        `json:"name" validate:"required"`
	Type        ParameterType `json:"type" validate:"required"`
	Value       any           `json:"value" validate:"required"`
	Description string        `json:"description,omitempty"`
}

type RunnableModel struct {
	ID                 string                    `json:"id" validate:"required"`
	Name               string                    `json:"name" validate:"required"`
	Code               string                    `json:"code" validate:"required"`
	Language           CodeLanguage              `json:"language"`
	IntegrationID      string                    `json:"integrationId"`
	IntegrationVersion string                    `json:"integrationVersion"`
	Ports              []RunnableModelPort       `json:"ports" validate:"required"`
	Parameters         []RunnableModelParameter  `json:"parameters,omitempty"`
	Connections        []RunnableModelConnection `json:"connections" validate:"required"`
}

type RunnableManifest struct {
	Models        []*RunnableModel       `json:"models"`
	Count         int                    `json:"count"`
	SimulationID  string                 `json:"simulationId"`
	MaxTime       float64                `json:"maxTime,omitempty"` // 0 = no limit
	OutputSources []RunnableOutputSource `json:"outputSources,omitempty"`
}

// RunnableOutputSource links an exposed output to the runner that emits it.
type RunnableOutputSource struct {
	PortID string    `json:"portId"`
	Source ModelLink `json:"source"`
}
