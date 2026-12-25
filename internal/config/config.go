package config

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/rs/zerolog/log"
	"github.com/spf13/viper"
)

// Minutos de timeout no canal proibido
const (
	defaultAutoMuteDuration = 60
	maxAutoMuteDuration     = 28 * 24 * 60 // Limite do Discord
)

type Config struct {
	Token                   string `mapstructure:"TOKEN"`
	ServerID                string `mapstructure:"SERVER_ID"`
	RoleDev                 string `mapstructure:"ROLE_DEV"`
	RoleDirecao             string `mapstructure:"ROLE_DIRECAO"`
	RoleNEEI                string `mapstructure:"ROLE_NEEI"`
	RoleTecnologico         string `mapstructure:"ROLE_DEPTEC"`
	RoleApoio               string `mapstructure:"ROLE_DEPAPE"`
	RoleImagem              string `mapstructure:"ROLE_DEPIMG"`
	RoleEventos             string `mapstructure:"ROLE_DEPEV"`
	RoleAssembleia          string `mapstructure:"ROLE_DEPASSEMBLEIA"`
	RoleFiscal              string `mapstructure:"ROLE_DEPFISCAL"`
	RolePresiDeptec         string `mapstructure:"ROLE_PRESI_DEPTEC"`
	RolePresiApe            string `mapstructure:"ROLE_PRESI_APE"`
	RolePresiImg            string `mapstructure:"ROLE_PRESI_IMG"`
	RolePresiEv             string `mapstructure:"ROLE_PRESI_EV"`
	RolePresiAssembleia     string `mapstructure:"ROLE_PRESI_ASSEMBLEIA"`
	RolePresiFiscal         string `mapstructure:"ROLE_PRESI_FISCAL"`
	RoleVicePresiDeptec     string `mapstructure:"ROLE_VICE_PRESI_DEPTEC"`
	RoleVicePresiApe        string `mapstructure:"ROLE_VICE_PRESI_APE"`
	RoleVicePresiImg        string `mapstructure:"ROLE_VICE_PRESI_IMG"`
	RoleVicePresiEv         string `mapstructure:"ROLE_VICE_PRESI_EV"`
	RoleVicePresiAssembleia string `mapstructure:"ROLE_VICE_PRESI_ASSEMBLEIA"`
	RoleVicePresiFiscal     string `mapstructure:"ROLE_VICE_PRESI_FISCAL"`
	MuteChannelID           string `mapstructure:"FORBIDDEN_CHANNEL_ID"`
	AutoMuteDuration        int    `mapstructure:"-"` // AUTO_MUTE_DURATION, lido à parte para um valor inválido não impedir o arranque
	LinksChannelID          string `mapstructure:"LINKS_CHANNEL_ID"`
	LogChannelID            string `mapstructure:"LOG_CHANNEL_ID"`
	TicketLogChannelID      string `mapstructure:"TICKET_LOG_CHANNEL_ID"`
}

func LoadConfig() (*Config, error) {

	// Especificamos o ficheiro env
	viper.SetConfigName("local")
	viper.SetConfigType("env")
	viper.AddConfigPath(".")

	// Lê variáveis de ambiente diretamente (TOKEN, ROLE_DEV, etc.)
	viper.AutomaticEnv()

	// Bind explícito para que Unmarshal() consiga ler env vars (necessário para Docker)
	for _, key := range []string{
		"TOKEN",
		"SERVER_ID",
		"ROLE_DEV",
		"ROLE_DIRECAO",
		"ROLE_NEEI",
		"ROLE_DEPTEC",
		"ROLE_DEPAPE",
		"ROLE_DEPIMG",
		"ROLE_DEPEV",
		"ROLE_DEPASSEMBLEIA",
		"ROLE_DEPFISCAL",
		"ROLE_PRESI_DEPTEC",
		"ROLE_PRESI_APE",
		"ROLE_PRESI_IMG",
		"ROLE_PRESI_EV",
		"ROLE_PRESI_ASSEMBLEIA",
		"ROLE_PRESI_FISCAL",
		"ROLE_VICE_PRESI_DEPTEC",
		"ROLE_VICE_PRESI_APE",
		"ROLE_VICE_PRESI_IMG",
		"ROLE_VICE_PRESI_EV",
		"ROLE_VICE_PRESI_ASSEMBLEIA",
		"ROLE_VICE_PRESI_FISCAL",
		"FORBIDDEN_CHANNEL_ID",
		"AUTO_MUTE_DURATION",
		"LINKS_CHANNEL_ID",
		"LOG_CHANNEL_ID",
		"TICKET_LOG_CHANNEL_ID",
	} {
		if err := viper.BindEnv(key); err != nil {
			return nil, fmt.Errorf("erro ao associar a variável %s: %w", key, err)
		}
	}

	// Ajuda se tivermos nested keys
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	// Lemos o ficheiro .env
	if err := viper.ReadInConfig(); err != nil {
		var configFileNotFoundError viper.ConfigFileNotFoundError
		// No Docker o ficheiro não existe, porque as variáveis já vêm do ambiente
		if !errors.As(err, &configFileNotFoundError) {
			return nil, err
		}
	}

	// Desconstrói para uma struct
	var config Config
	if err := viper.Unmarshal(&config); err != nil {
		return nil, err
	}

	// Verificamos campos obrigatórios
	if config.Token == "" {
		log.Fatal().Msg("ERRO: TOKEN vazio; verifica o local.env ou as variáveis de ambiente")
		return nil, fmt.Errorf("TOKEN vazio no local.env")
	}

	// Sem uma duração válida, o timeout do canal proibido acabava assim que começava ou era recusado
	minutes := viper.GetString("AUTO_MUTE_DURATION")
	var err error
	config.AutoMuteDuration, err = strconv.Atoi(strings.TrimSpace(minutes))
	if err != nil || config.AutoMuteDuration < 1 || config.AutoMuteDuration > maxAutoMuteDuration {
		if config.MuteChannelID != "" {
			log.Warn().Str("valor", minutes).Msgf("AUTO_MUTE_DURATION em falta ou inválido. A usar %d minutos.", defaultAutoMuteDuration)
		}
		config.AutoMuteDuration = defaultAutoMuteDuration
	}

	return &config, nil
}
