package service

import (
	"encoding/json"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestEncodeRechargePackagesValidatesAndPersistsConfiguration(t *testing.T) {
	packages := []model.RechargePackage{
		{Credits: 10000, URL: " https://shop.example/item/large "},
		{Credits: 2000, URL: "https://shop.example/item/medium"},
		{Credits: 1000, URL: "https://shop.example/item/small"},
		{Credits: 200, URL: "https://shop.example/item/mini"},
	}
	encoded, err := encodeRechargePackages(packages)
	if err != nil {
		t.Fatal(err)
	}
	var decoded []model.RechargePackage
	if err := json.Unmarshal([]byte(encoded), &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded) != 4 || decoded[0].Credits != 10000 || decoded[0].URL != "https://shop.example/item/large" {
		t.Fatalf("decoded packages = %+v", decoded)
	}
}

func TestEncodeRechargePackagesRejectsInvalidOrAmbiguousPackages(t *testing.T) {
	valid := []model.RechargePackage{
		{Credits: 10000, URL: "https://shop.example/a"},
		{Credits: 2000, URL: "https://shop.example/b"},
		{Credits: 1000, URL: "https://shop.example/c"},
		{Credits: 200, URL: "https://shop.example/d"},
	}
	cases := []struct {
		name string
		edit func([]model.RechargePackage) []model.RechargePackage
	}{
		{name: "wrong package count", edit: func(p []model.RechargePackage) []model.RechargePackage { return p[:3] }},
		{name: "duplicate credits", edit: func(p []model.RechargePackage) []model.RechargePackage { p[1].Credits = p[0].Credits; return p }},
		{name: "non-positive credits", edit: func(p []model.RechargePackage) []model.RechargePackage { p[0].Credits = 0; return p }},
		{name: "http URL", edit: func(p []model.RechargePackage) []model.RechargePackage { p[0].URL = "http://shop.example/a"; return p }},
		{name: "URL credentials", edit: func(p []model.RechargePackage) []model.RechargePackage {
			p[0].URL = "https://user:pass@shop.example/a"
			return p
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			packages := append([]model.RechargePackage(nil), valid...)
			if _, err := encodeRechargePackages(tc.edit(packages)); err == nil {
				t.Fatal("invalid package settings were accepted")
			}
		})
	}
}

func TestNormalizeContactQRCodeURL(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  string
		valid bool
	}{
		{value: " https://images.example/contact.png ", want: "https://images.example/contact.png", valid: true},
		{value: "", want: "", valid: true},
		{value: "http://images.example/contact.png"},
		{value: "https://user:pass@images.example/contact.png"},
		{value: "https:///missing-host"},
	} {
		got, err := normalizeContactQRCodeURL(tc.value)
		if tc.valid && (err != nil || got != tc.want) {
			t.Errorf("normalizeContactQRCodeURL(%q) = %q, %v", tc.value, got, err)
		}
		if !tc.valid && err == nil {
			t.Errorf("normalizeContactQRCodeURL(%q) accepted invalid URL", tc.value)
		}
	}
}
