package shared

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"
)

type Config struct {
	Database       Database       `mapstructure:"database"`
	Server         Server         `mapstructure:"server"`
	BootstrapAdmin BootstrapAdmin `mapstructure:"-"`
}

type Database struct {
	Driver string `mapstructure:"driver"`
	Dsn    string `mapstructure:"dsn"`
}

type Server struct {
	Address      string `mapstructure:"address"`
	CookieSecure bool   `mapstructure:"cookie_secure"`
}

type BootstrapAdmin struct {
	Email    string
	Password string
}

func LoadConfig(paths ...string) (Config, error) {
	if len(paths) == 0 {
		return Config{}, fmt.Errorf("indique ao menos um caminho de configuração")
	}

	var config Config
	v := viper.New()
	v.SetConfigName("gestao")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	v.SetDefault("server.address", "127.0.0.1:8080")
	v.SetDefault("server.cookie_secure", false)
	if err := v.BindEnv("server.address", "HTTP_ADDR"); err != nil {
		return Config{}, fmt.Errorf("falha ao vincular variável HTTP_ADDR: %w", err)
	}
	if err := v.BindEnv("server.cookie_secure", "COOKIE_SECURE"); err != nil {
		return Config{}, fmt.Errorf("falha ao vincular variável COOKIE_SECURE: %w", err)
	}
	if err := v.BindEnv("bootstrap_admin.email", "BOOTSTRAP_ADMIN_EMAIL"); err != nil {
		return Config{}, fmt.Errorf("falha ao vincular variável BOOTSTRAP_ADMIN_EMAIL: %w", err)
	}
	if err := v.BindEnv("bootstrap_admin.password", "BOOTSTRAP_ADMIN_PASSWORD"); err != nil {
		return Config{}, fmt.Errorf("falha ao vincular variável BOOTSTRAP_ADMIN_PASSWORD: %w", err)
	}

	for _, p := range paths {
		v.AddConfigPath(os.ExpandEnv(p))
	}

	if err := v.ReadInConfig(); err != nil {
		return Config{}, fmt.Errorf("falha ao ler configuração gestao: %w", err)
	}
	if err := v.Unmarshal(&config); err != nil {
		return Config{}, fmt.Errorf("falha ao interpretar configuração gestao: %w", err)
	}
	config.BootstrapAdmin.Email = v.GetString("bootstrap_admin.email")
	config.BootstrapAdmin.Password = v.GetString("bootstrap_admin.password")

	return config, nil
}
