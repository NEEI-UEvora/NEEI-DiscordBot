package commands

import (
	"NEEI-DiscordBot/internal/config"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

// maxBanDelete é o máximo de tempo que o Discord aceita para apagar mensagens ao banir
const maxBanDelete = 7 * 24 * time.Hour

func init() {
	AddCommand(func(cfg *config.Config) BotCommand {
		return BotCommand{

			Definition: &discordgo.ApplicationCommand{
				Name:        "ban",
				Description: "Bane um membro",
				Options: []*discordgo.ApplicationCommandOption{
					{
						Type: discordgo.ApplicationCommandOptionUser,
						Name: "membro", Description: "Membro a ser banido",
						Required: true,
					},
					{
						Type: discordgo.ApplicationCommandOptionString,
						Name: "razao", Description: "Razao pela qual membro foi banido",
						Required:  true,
						MaxLength: 512, // Limite do Discord
					},
					{
						Type: discordgo.ApplicationCommandOptionString,
						Name: "apagar", Description: "Apaga as mensagens enviadas neste tempo (e.g 30m, 24h, 7d), até 7 dias",
						Required: false,
					},
				},
			},

			Handler:       banHandler,
			RequiredRoles: []string{cfg.RoleDev, cfg.RoleDirecao, cfg.RolePresiApe, cfg.RolePresiDeptec},
			Cooldown:      5 * time.Second,
			Ephemeral:     true,
		}
	})
}

// banHandler contém a lógica do comando
func banHandler(s *discordgo.Session, i *discordgo.InteractionCreate) {

	// Detetamos o user a ser banido, a razão e o tempo de mensagens a apagar nas options
	optionsMap := make(map[string]*discordgo.ApplicationCommandInteractionDataOption)
	for _, option := range i.ApplicationCommandData().Options {
		optionsMap[option.Name] = option
	}
	user := optionsMap["membro"].UserValue(s)
	reason := optionsMap["razao"].StringValue()

	// Verifica se o ID de user a ser banido é o mesmo do User que invocou a interação
	if user.ID == i.Member.User.ID {
		EditDeferredResponse(s, i, "Não te podes banir a ti próprio.")
		return
	}

	if len(reason) <= 0 {
		EditDeferredResponse(s, i, "Não podes banir um membro sem razão")
		return
	}

	// Sem o argumento não apagamos mensagens
	var deleteTime time.Duration
	if option, ok := optionsMap["apagar"]; ok {
		var err error
		deleteTime, err = parseBanDelete(option.StringValue())
		if err != nil {
			EditDeferredResponse(s, i, "ERRO: O membro não foi banido. O tempo de mensagens a apagar tem de estar entre 1s e 7d (e.g 30m, 24h, 7d).")
			return
		}
	}

	// Execução comando
	err := banMember(s, i.GuildID, user.ID, reason, deleteTime)
	if err != nil {
		EditDeferredResponse(s, i, "ERRO: Falha ao banir membro.")
		return
	}

	msg := "Membro foi banido com sucesso."
	if deleteTime > 0 {
		msg += fmt.Sprintf(" As mensagens enviadas desde <t:%d:f> foram apagadas.", time.Now().Add(-deleteTime).Unix())
	}
	EditDeferredResponse(s, i, msg)
}

// parseBanDelete lê um tempo como o do /timeout, aceitando também dias (e.g 7d)
func parseBanDelete(value string) (time.Duration, error) {
	value = strings.TrimSpace(value)

	var duration time.Duration
	var err error
	if daysStr, ok := strings.CutSuffix(value, "d"); ok {
		var days uint64
		days, err = strconv.ParseUint(daysStr, 10, 8)
		duration = time.Duration(days) * 24 * time.Hour
	} else {
		duration, err = time.ParseDuration(value)
	}
	if err != nil {
		return 0, err
	}

	if duration < time.Second || duration > maxBanDelete {
		return 0, fmt.Errorf("tempo fora dos limites: %s", duration)
	}
	return duration, nil
}

// banMember bane um membro e apaga as mensagens que enviou no tempo indicado.
// O discordgo só permite dias inteiros, por isso fazemos o pedido como na documentação:
// https://docs.discord.com/developers/resources/guild#create-guild-ban
func banMember(s *discordgo.Session, guildID, userID, reason string, deleteTime time.Duration) error {
	data := struct {
		DeleteMessageSeconds int `json:"delete_message_seconds"`
	}{int(deleteTime.Seconds())}

	// A razão vai no header, que só aceita texto com encoding de URL
	_, err := s.RequestWithBucketID(http.MethodPut, discordgo.EndpointGuildBan(guildID, userID), data,
		discordgo.EndpointGuildBan(guildID, ""), discordgo.WithAuditLogReason(url.PathEscape(reason)))
	return err
}
