package config

import (
	"fmt"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	Server     ServerConfig
	Velero     VeleroConfig
	Kubeconfig string // Deprecated - for migration only
	Cluster    ClusterConfig
	Auth       AuthConfig
}

type ServerConfig struct {
	Host           string
	Port           string
	AllowedOrigins string
	TrustedProxies string // comma-separated IPs/CIDRs of proxies allowed to set X-Forwarded-For
}

func (s ServerConfig) Address() string {
	return fmt.Sprintf("%s:%s", s.Host, s.Port)
}

type VeleroConfig struct {
	Namespace string
}

type ClusterConfig struct {
	StorageType   string // "sqlite", "kubernetes", or "auto"
	DBPath        string // SQLite database path
	EncryptionKey string // AES encryption key (32 bytes)
	Namespace     string // K8s namespace for ConfigMap/Secrets
	ConfigMapName string // ConfigMap name for cluster metadata
}

type AuthConfig struct {
	Mode               string
	JWTSecret          string
	JWTExpiration      time.Duration
	CookieSecure       string // "auto", "true" or "false"
	Users              string // basic mode: "user:hash:role,..."
	OIDCIssuer         string
	OIDCClientID       string
	OIDCClientSecret   string
	OIDCRedirectURL    string
	OIDCRoleClaim      string
	OIDCAdminGroups    string
	OIDCOperatorGroups string
	OIDCDefaultRole    string
	FrontendURL        string
}

func LoadConfig() (*Config, error) {
	viper.SetDefault("SERVER_HOST", "0.0.0.0")
	viper.SetDefault("SERVER_PORT", "8080")
	viper.SetDefault("SERVER_ALLOWED_ORIGINS", "http://localhost:3000,http://localhost:3001")
	viper.SetDefault("SERVER_TRUSTED_PROXIES", "")
	viper.SetDefault("VELERO_NAMESPACE", "velero")
	viper.SetDefault("KUBECONFIG", "")

	// Cluster storage defaults
	viper.SetDefault("CLUSTER_STORAGE_TYPE", "auto")
	viper.SetDefault("CLUSTER_DB_PATH", "./clusters.db")
	viper.SetDefault("CLUSTER_ENCRYPTION_KEY", "")
	viper.SetDefault("CLUSTER_K8S_NAMESPACE", "velero")
	viper.SetDefault("CLUSTER_CONFIGMAP_NAME", "velero-dashboard-clusters")

	// Auth defaults
	viper.SetDefault("AUTH_MODE", "none")
	viper.SetDefault("JWT_SECRET", "")
	viper.SetDefault("JWT_EXPIRATION", "24h")
	viper.SetDefault("AUTH_COOKIE_SECURE", "auto")
	viper.SetDefault("AUTH_USERS", "")
	viper.SetDefault("OIDC_ISSUER", "")
	viper.SetDefault("OIDC_CLIENT_ID", "")
	viper.SetDefault("OIDC_CLIENT_SECRET", "")
	viper.SetDefault("OIDC_REDIRECT_URL", "")
	viper.SetDefault("OIDC_ROLE_CLAIM", "groups")
	viper.SetDefault("OIDC_ADMIN_GROUPS", "velero-admins")
	viper.SetDefault("OIDC_OPERATOR_GROUPS", "velero-operators")
	viper.SetDefault("OIDC_DEFAULT_ROLE", "viewer")
	viper.SetDefault("FRONTEND_URL", "http://localhost:3001")

	viper.AutomaticEnv()
	_ = viper.ReadInConfig()

	expiration, err := time.ParseDuration(viper.GetString("JWT_EXPIRATION"))
	if err != nil {
		expiration = 24 * time.Hour
	}

	return &Config{
		Server: ServerConfig{
			Host:           viper.GetString("SERVER_HOST"),
			Port:           viper.GetString("SERVER_PORT"),
			AllowedOrigins: viper.GetString("SERVER_ALLOWED_ORIGINS"),
			TrustedProxies: viper.GetString("SERVER_TRUSTED_PROXIES"),
		},
		Velero: VeleroConfig{
			Namespace: viper.GetString("VELERO_NAMESPACE"),
		},
		Kubeconfig: viper.GetString("KUBECONFIG"),
		Cluster: ClusterConfig{
			StorageType:   viper.GetString("CLUSTER_STORAGE_TYPE"),
			DBPath:        viper.GetString("CLUSTER_DB_PATH"),
			EncryptionKey: viper.GetString("CLUSTER_ENCRYPTION_KEY"),
			Namespace:     viper.GetString("CLUSTER_K8S_NAMESPACE"),
			ConfigMapName: viper.GetString("CLUSTER_CONFIGMAP_NAME"),
		},
		Auth: AuthConfig{
			Mode:               viper.GetString("AUTH_MODE"),
			JWTSecret:          viper.GetString("JWT_SECRET"),
			JWTExpiration:      expiration,
			CookieSecure:       viper.GetString("AUTH_COOKIE_SECURE"),
			Users:              viper.GetString("AUTH_USERS"),
			OIDCIssuer:         viper.GetString("OIDC_ISSUER"),
			OIDCClientID:       viper.GetString("OIDC_CLIENT_ID"),
			OIDCClientSecret:   viper.GetString("OIDC_CLIENT_SECRET"),
			OIDCRedirectURL:    viper.GetString("OIDC_REDIRECT_URL"),
			OIDCRoleClaim:      viper.GetString("OIDC_ROLE_CLAIM"),
			OIDCAdminGroups:    viper.GetString("OIDC_ADMIN_GROUPS"),
			OIDCOperatorGroups: viper.GetString("OIDC_OPERATOR_GROUPS"),
			OIDCDefaultRole:    viper.GetString("OIDC_DEFAULT_ROLE"),
			FrontendURL:        viper.GetString("FRONTEND_URL"),
		},
	}, nil
}
