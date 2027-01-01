package cluster

import (
	"encoding/base64"
	"fmt"
	"net/url"

	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

// TokenToKubeconfig generates a kubeconfig YAML from token-based auth.
//
// The document is built as a struct and serialized by client-go, never by
// string formatting, so user input (name, server, token, CA) can't inject
// extra YAML keys such as an `exec` credential plugin.
func TokenToKubeconfig(clusterName, apiServer, token, caCert string, insecureSkipTLS bool) string {
	cluster := clientcmdapi.NewCluster()
	cluster.Server = apiServer
	if insecureSkipTLS {
		cluster.InsecureSkipTLSVerify = true
	} else if caCert != "" {
		// Accept the CA either base64-encoded or as raw PEM.
		if decoded, err := base64.StdEncoding.DecodeString(caCert); err == nil {
			cluster.CertificateAuthorityData = decoded
		} else {
			cluster.CertificateAuthorityData = []byte(caCert)
		}
	}

	authInfo := clientcmdapi.NewAuthInfo()
	authInfo.Token = token

	kctx := clientcmdapi.NewContext()
	kctx.Cluster = clusterName
	kctx.AuthInfo = clusterName

	cfg := clientcmdapi.NewConfig()
	cfg.Clusters[clusterName] = cluster
	cfg.AuthInfos[clusterName] = authInfo
	cfg.Contexts[clusterName] = kctx
	cfg.CurrentContext = clusterName

	out, err := clientcmd.Write(*cfg)
	if err != nil {
		// Serializing an in-memory config with plain string fields can't fail
		// in practice; return an empty document that ValidateKubeconfig rejects.
		return ""
	}
	return string(out)
}

// ValidateKubeconfig checks a kubeconfig submitted through the API before it
// is stored or used. It rejects anything that would make the dashboard run a
// local program or read local files:
//
//   - exec credential plugins and auth-provider plugins (command execution)
//   - tokenFile, client-certificate, client-key and certificate-authority file
//     paths (e.g. pointing tokenFile at the dashboard's own ServiceAccount token
//     would send it to an attacker-controlled API server)
//
// Kubeconfigs created declaratively as Kubernetes Secrets (GitOps mode) are not
// passed through here: writing those already requires cluster access.
func ValidateKubeconfig(kubeconfig string) error {
	if kubeconfig == "" {
		return fmt.Errorf("kubeconfig is empty")
	}
	cfg, err := clientcmd.Load([]byte(kubeconfig))
	if err != nil {
		return fmt.Errorf("invalid kubeconfig: %w", err)
	}
	if len(cfg.Clusters) == 0 {
		return fmt.Errorf("kubeconfig has no clusters")
	}

	for name, c := range cfg.Clusters {
		if c.CertificateAuthority != "" {
			return fmt.Errorf("cluster %q: certificate-authority file paths are not allowed, use certificate-authority-data", name)
		}
		u, err := url.Parse(c.Server)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return fmt.Errorf("cluster %q: server must be an http(s) URL", name)
		}
	}
	for name, a := range cfg.AuthInfos {
		switch {
		case a.Exec != nil:
			return fmt.Errorf("user %q: exec credential plugins are not allowed", name)
		case a.AuthProvider != nil:
			return fmt.Errorf("user %q: auth-provider plugins are not allowed", name)
		case a.TokenFile != "":
			return fmt.Errorf("user %q: tokenFile is not allowed, use token", name)
		case a.ClientCertificate != "" || a.ClientKey != "":
			return fmt.Errorf("user %q: client certificate/key file paths are not allowed, use client-certificate-data/client-key-data", name)
		}
	}
	return nil
}
