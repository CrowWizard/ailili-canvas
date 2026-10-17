package service

import (
    "strings"
    "testing"
)

func TestMediaAccessSecretsAreRemovedWithoutLosingObjectContext(t *testing.T) {
    raw := `{"image_url":"https://canvas.test/media/files/object/content?ticket=secret-jwt&purpose=upstream","source":"https://silo.test/bucket/object?X-Amz-Credential=secret-access%2Fscope\u0026X-Amz-Signature=secret-signature\u0026X-Amz-Security-Token=secret-session","ticket":"secret-json"}`
    result := RedactMediaAccessSecrets(raw)
    for _, secret := range []string{"secret-jwt", "secret-access", "secret-signature", "secret-session", "secret-json"} {
        if strings.Contains(result, secret) { t.Fatalf("media credential leaked: %s", result) }
    }
    if !strings.Contains(result, "/media/files/object/content") || !strings.Contains(result, "purpose=upstream") || !strings.Contains(result, "/bucket/object") { t.Fatalf("object diagnostics lost: %s", result) }
}
