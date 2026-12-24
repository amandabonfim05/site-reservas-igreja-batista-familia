package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAjustarNeon(t *testing.T) {
	for de, para := range map[string]string{
		"postgresql://u:p@ep-x-pooler.c-1.us-east-1.aws.neon.tech/neondb?sslmode=require&channel_binding=require": "postgresql://u:p@ep-x.c-1.us-east-1.aws.neon.tech/neondb?sslmode=require",
		"postgres://u:p@localhost/igreja?sslmode=disable":                                                         "postgres://u:p@localhost/igreja?sslmode=disable",
	} {
		if v := ajustarNeon(de); v != para {
			t.Errorf("veio %s", v)
		}
	}
}

func TestGravarEnv(t *testing.T) {
	f := filepath.Join(t.TempDir(), ".env")
	os.WriteFile(f, []byte("DATABASE_URL=x\n# nota\nSMTP_DE=\n"), 0o600)
	if err := gravarEnv(f, [][2]string{{"SMTP_DE", "a@b.c"}, {"SMTP_SENHA", "s"}}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f); string(b) != "DATABASE_URL=x\n# nota\nSMTP_DE=a@b.c\nSMTP_SENHA=s\n" {
		t.Fatal(string(b))
	}
}
