package config

import "github.com/spf13/viper"

type Config struct {
	ConfigFile string
	LogLevel   string
}

func Load(configFile string, logLevel string) (Config, error) {
	v := viper.New()
	v.SetDefault("log_level", "info")

	if configFile != "" {
		v.SetConfigFile(configFile)
		if err := v.ReadInConfig(); err != nil {
			return Config{}, err
		}
	}

	if logLevel != "" {
		v.Set("log_level", logLevel)
	}

	return Config{
		ConfigFile: configFile,
		LogLevel:   v.GetString("log_level"),
	}, nil
}
