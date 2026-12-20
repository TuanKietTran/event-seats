package mail

import (
	"context"
	"errors"
	"testing"
)

func TestParseSMTPURL(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		from    string
		want    smtpConfig
		wantErr bool
	}{
		{name: "plain defaults", raw: "smtp://mail.example.com", want: smtpConfig{host: "mail.example.com", port: 587, from: "seats@localhost"}},
		{name: "auth and port", raw: "smtp://user:pass@mail.example.com:2525", from: "seats@example.com", want: smtpConfig{host: "mail.example.com", port: 2525, username: "user", password: "pass", from: "seats@example.com"}},
		{name: "implicit tls", raw: "smtps://mail.example.com", want: smtpConfig{host: "mail.example.com", port: 465, from: "seats@localhost", implicitTLS: true}},
		{name: "bad scheme", raw: "http://mail.example.com", wantErr: true},
		{name: "missing host", raw: "smtp://:587", wantErr: true},
		{name: "bad port", raw: "smtp://mail.example.com:99999", wantErr: true},
		{name: "path", raw: "smtp://mail.example.com/inbox", wantErr: true},
		{name: "query", raw: "smtp://mail.example.com?x=1", wantErr: true},
		{name: "bad from", raw: "smtp://mail.example.com", from: "a b@example.com", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSMTPURL(tt.raw, tt.from)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseSMTPURL(%q) = %+v, want error", tt.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseSMTPURL(%q): %v", tt.raw, err)
			}
			if got != tt.want {
				t.Fatalf("parseSMTPURL(%q) = %+v, want %+v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestNewSenderDisabledWhenUnset(t *testing.T) {
	sender, err := NewSender("", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := sender.Send(context.Background(), "a@example.com", "hi", "body"); !errors.Is(err, ErrDisabled) {
		t.Fatalf("Send = %v, want ErrDisabled", err)
	}
}
