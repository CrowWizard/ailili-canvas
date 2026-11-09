package model

import (
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

func TestUserVIPExpiryColumn(t *testing.T) {
	for _, value := range []any{&User{}, &AdminUser{}} {
		parsed, err := schema.Parse(value, &sync.Map{}, schema.NamingStrategy{})
		if err != nil {
			t.Fatal(err)
		}
		field := parsed.LookUpField("VIPExpiresAt")
		if field == nil || field.DBName != "vip_expires_at" {
			t.Fatalf("%T VIP expiry mapping = %+v, want vip_expires_at", value, field)
		}
	}
}
