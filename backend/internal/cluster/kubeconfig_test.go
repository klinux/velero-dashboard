package cluster

import (
	"encoding/base64"
	"strings"
	"testing"

	"k8s.io/client-go/tools/clientcmd"
)

func TestTokenToKubeconfigBasic(t *testing.T) {
	kc := TokenToKubeconfig("my-cluster", "https://api.example.com:6443", "my-token", "", false)

	if !strings.Contains(kc, "server: https://api.example.com:6443") {
		t.Error("Missing server URL")
	}
	if !strings.Contains(kc, "token: my-token") {
		t.Error("Missing token")
	}
	if !strings.Contains(kc, "name: my-cluster") {
		t.Error("Missing cluster name")
	}
	if !strings.Contains(kc, "current-context: my-cluster") {
		t.Error("Missing current-context")
	}
	if strings.Contains(kc, "insecure-skip-tls-verify") {
		t.Error("Should not contain insecure-skip-tls-verify")
	}
	if strings.Contains(kc, "certificate-authority-data") {
		t.Error("Should not contain certificate-authority-data")
	}
}

func TestTokenToKubeconfigInsecureSkipTLS(t *testing.T) {
	kc := TokenToKubeconfig("test", "https://api.example.com", "token", "", true)

	if !strings.Contains(kc, "insecure-skip-tls-verify: true") {
		t.Error("Missing insecure-skip-tls-verify")
	}
	if strings.Contains(kc, "certificate-authority-data") {
		t.Error("Should not contain CA cert when skipTLS is true")
	}
}

func TestTokenToKubeconfigWithCACert(t *testing.T) {
	// Already base64 encoded
	caCert := base64.StdEncoding.EncodeToString([]byte("my-ca-cert"))
	kc := TokenToKubeconfig("test", "https://api.example.com", "token", caCert, false)

	if !strings.Contains(kc, "certificate-authority-data: "+caCert) {
		t.Error("Missing or incorrect CA certificate")
	}
	if strings.Contains(kc, "insecure-skip-tls-verify") {
		t.Error("Should not contain insecure-skip-tls-verify with CA cert")
	}
}

func TestTokenToKubeconfigWithRawCACert(t *testing.T) {
	// Raw cert (not base64) should be encoded
	rawCert := "-----BEGIN CERTIFICATE-----\nMIIDxTCC..."
	kc := TokenToKubeconfig("test", "https://api.example.com", "token", rawCert, false)

	expected := base64.StdEncoding.EncodeToString([]byte(rawCert))
	if !strings.Contains(kc, "certificate-authority-data: "+expected) {
		t.Error("Raw CA cert should be base64 encoded")
	}
}

func TestTokenToKubeconfigInsecureOverridesCACert(t *testing.T) {
	// When both insecureSkipTLS and caCert are set, insecure wins
	kc := TokenToKubeconfig("test", "https://api.example.com", "token", "some-cert", true)

	if !strings.Contains(kc, "insecure-skip-tls-verify: true") {
		t.Error("insecure-skip-tls-verify should be set")
	}
	if strings.Contains(kc, "certificate-authority-data") {
		t.Error("CA cert should not be present when insecure is true")
	}
}

func TestTokenToKubeconfigIsValidYAML(t *testing.T) {
	kc := TokenToKubeconfig("prod", "https://k8s.prod.example.com:6443", "eyJhbGciOiJSUzI1NiI...", "", true)

	if !strings.Contains(kc, "apiVersion: v1") {
		t.Error("Missing apiVersion")
	}
	if !strings.Contains(kc, "kind: Config") {
		t.Error("Missing kind")
	}
	if !strings.Contains(kc, "clusters:") {
		t.Error("Missing clusters section")
	}
	if !strings.Contains(kc, "contexts:") {
		t.Error("Missing contexts section")
	}
	if !strings.Contains(kc, "users:") {
		t.Error("Missing users section")
	}
}

func TestTokenToKubeconfigRejectsYAMLInjection(t *testing.T) {
	// A token with newlines used to inject an exec credential plugin into the
	// generated YAML, which client-go would then run.
	injected := "x\n    exec:\n      apiVersion: client.authentication.k8s.io/v1\n      command: /bin/id"
	kc := TokenToKubeconfig("c", "https://1.2.3.4", injected, "", false)

	if err := ValidateKubeconfig(kc); err != nil {
		t.Fatalf("generated kubeconfig should be valid, got %v", err)
	}
	cfg, err := clientcmd.Load([]byte(kc))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AuthInfos["c"].Exec != nil {
		t.Fatal("token input injected an exec plugin")
	}
	if cfg.AuthInfos["c"].Token != injected {
		t.Fatal("token should be preserved verbatim as a string")
	}

	// Same for the cluster name and server fields.
	kc = TokenToKubeconfig("c\nusers: []", "https://x\n  insecure-skip-tls-verify: true", "t", "", false)
	cfg, err = clientcmd.Load([]byte(kc))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cfg.Clusters {
		if c.InsecureSkipTLSVerify {
			t.Fatal("server input injected insecure-skip-tls-verify")
		}
	}
}

func TestValidateKubeconfig(t *testing.T) {
	base := func(user string) string {
		return `apiVersion: v1
kind: Config
clusters:
- name: c
  cluster:
    server: https://k8s.example.com
contexts:
- name: c
  context: {cluster: c, user: u}
current-context: c
users:
- name: u
  user:
` + user
	}

	tests := []struct {
		name    string
		kc      string
		wantErr bool
	}{
		{"token ok", base("    token: abc\n"), false},
		{"exec", base("    exec:\n      apiVersion: client.authentication.k8s.io/v1\n      command: /bin/sh\n"), true},
		{"auth-provider", base("    auth-provider:\n      name: gcp\n"), true},
		{"tokenFile", base("    tokenFile: /var/run/secrets/kubernetes.io/serviceaccount/token\n"), true},
		{"client cert path", base("    client-certificate: /etc/passwd\n"), true},
		{"client key path", base("    client-key: /etc/passwd\n"), true},
		{"ca path", strings.Replace(base("    token: abc\n"), "server: https://k8s.example.com", "server: https://k8s.example.com\n    certificate-authority: /etc/passwd", 1), true},
		{"non-http server", strings.Replace(base("    token: abc\n"), "https://k8s.example.com", "unix:///var/run/docker.sock", 1), true},
		{"empty", "", true},
		{"garbage", "::not yaml::", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateKubeconfig(tt.kc)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateKubeconfig() err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
