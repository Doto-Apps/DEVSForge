package lib

import (
	shared "devsforge-shared"
	"devsforge/enum"
	"devsforge/json"
	"devsforge/model"
	"reflect"
	"testing"
)

func TestWebAppPresentationKeepsOutputBindings(t *testing.T) {
	contract := json.WebAppContract{
		InputPortBindings:  []json.WebAppPortBinding{{BindingKey: "root::in::command", Name: "command"}},
		OutputPortBindings: []json.WebAppPortBinding{{BindingKey: "root::out::status", Name: "status"}},
	}
	schema := BuildWebAppSkeleton(contract, "Demo")
	schema.Presentation.Widgets = append(schema.Presentation.Widgets, json.WebAppWidget{
		ID: "lamp", Title: "Status light", Kind: "status-light", BindingKey: "root::out::status",
		ValuePath: "gate.open", ActiveValue: "true",
	})
	if err := ValidateWebAppUISchemaAgainstContract(schema, contract); err != nil {
		t.Fatal(err)
	}
	schema.Presentation.Widgets[1].BindingKey = "root::in::command"
	if err := ValidateWebAppUISchemaAgainstContract(schema, contract); err == nil {
		t.Fatal("expected a widget bound to an input port to be rejected")
	}
	schema.Version = 1
	schema.Presentation = nil
	if err := ValidateWebAppUISchemaAgainstContract(schema, contract); err != nil {
		t.Fatalf("legacy schema should still be valid: %v", err)
	}
}

func TestManifestLinksRenamedNestedOutputToRunner(t *testing.T) {
	atomic := buildAtomicModel("source", nil)
	inner := buildCoupledRoot("inner", atomic.ID, nil)
	inner.Ports = []json.ModelPort{{ID: "inner-id", Name: "forwarded", Type: enum.ModelPortDirectionOut}}
	inner.Connections = []json.ModelConnection{{
		From: json.ModelLink{InstanceID: "child-instance-1", Port: "out1"},
		To:   json.ModelLink{InstanceID: "root", Port: "inner-id"},
	}}
	outer := buildCoupledRoot("outer", inner.ID, nil)
	outer.Ports = []json.ModelPort{{ID: "root-id", Name: "admitted", Type: enum.ModelPortDirectionOut}}
	outer.Connections = []json.ModelConnection{{
		From: json.ModelLink{InstanceID: "child-instance-1", Port: "forwarded"},
		To:   json.ModelLink{InstanceID: "root", Port: "root-id"},
	}}
	manifest, err := ModelToManifest([]model.Model{outer, inner, atomic}, outer.ID, "run", 30, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []shared.RunnableOutputSource{{
		PortID: "root-id",
		Source: shared.ModelLink{ID: "outer/child-instance-1/child-instance-1", Port: "out1"},
	}}
	if !reflect.DeepEqual(manifest.OutputSources, want) {
		t.Fatalf("output sources = %#v, want %#v", manifest.OutputSources, want)
	}
}
