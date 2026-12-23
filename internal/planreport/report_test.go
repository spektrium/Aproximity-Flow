package planreport

import "testing"

func TestParseKeepsAllowlistedResourcesAndOldCounts(t *testing.T) {
	raw := []byte(`{"format_version":"1.2","terraform_version":"1.10.8","resource_changes":[
		{"address":"proxmox_virtual_environment_vm.web","type":"proxmox_virtual_environment_vm","change":{"actions":["create"]}},
		{"address":"proxmox_virtual_environment_vm.old","type":"proxmox_virtual_environment_vm","change":{"actions":["delete"]}},
		{"address":"null_resource.keep","type":"null_resource","change":{"actions":["no-op"]}}
	]}`)
	sum := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	report, err := Parse("tofu", sum, "", raw)
	if err != nil {
		t.Fatal(err)
	}
	if report.Create != 1 || report.Delete != 1 || len(report.Resources) != 2 {
		t.Fatalf("%+v", report)
	}
	legacy := Report{Tool: "tofu", Version: "1.10.8", PlanSHA256: sum, Create: 1}
	if !legacy.Valid(sum) {
		t.Fatal("legacy report without resources must stay valid")
	}
}

func TestParseRedactsUnsafeAddress(t *testing.T) {
	raw := []byte(`{"format_version":"1.2","terraform_version":"1.10.8","resource_changes":[
		{"address":"aws_instance.x[\"${secret}\"]","type":"aws_instance","change":{"actions":["update"]}}
	]}`)
	sum := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	report, err := Parse("terraform", sum, "", raw)
	if err != nil {
		t.Fatal(err)
	}
	if report.Resources[0].Address != "aws_instance" {
		t.Fatalf("%+v", report.Resources[0])
	}
}
