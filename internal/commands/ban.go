package commands

import (
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/moderation"
	"fmt"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/omit"
	"github.com/rs/zerolog/log"
)

// maxBanDelete é o máximo de tempo que o Discord aceita para apagar mensagens ao banir
const maxBanDelete = 7 * 24 * time.Hour

func init() {
	AddCommand(func(cfg *config.Config) BotCommand {
		return BotCommand{

			Definition: discord.SlashCommandCreate{
				Name:        "ban",
				Description: "Bane um membro",
				Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionUser{
						Name: "membro", Description: "Membro a ser banido",
						Required: true,
					},
					discord.ApplicationCommandOptionString{
						Name: "razao", Description: "Razao pela qual membro foi banido",
						Required:  true,
						MaxLength: omit.Ptr(512), // Limite do Discord
					},
					discord.ApplicationCommandOptionString{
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
func banHandler(e *events.ApplicationCommandInteractionCreate) {

	// Detetamos o user a ser banido, a razão e o tempo de mensagens a apagar nas options
	data := e.SlashCommandInteractionData()
	user := data.User("membro")
	reason := data.String("razao")

	// Verifica se o ID de user a ser banido é o mesmo do User que invocou a interação
	if user.ID == e.User().ID {
		EditDeferredResponse(e, "Não te podes banir a ti próprio.")
		return
	}

	if len(reason) <= 0 {
		EditDeferredResponse(e, "Não podes banir um membro sem razão")
		return
	}

	// Sem o argumento não apagamos mensagens
	var deleteTime time.Duration
	if value, ok := data.OptString("apagar"); ok {
		var err error
		deleteTime, err = moderation.ParseDuration(value, time.Second, maxBanDelete)
		if err != nil {
			EditDeferredResponse(e, "ERRO: O membro não foi banido. O tempo de mensagens a apagar tem de estar entre 1s e 7d (e.g 30m, 24h, 7d).")
			return
		}
	}

	// Quem já saiu do servidor não tem cargos e também pode ser banido
	if target, ok := data.OptMember("membro"); ok {
		if msg := CheckRank(e, target.Member); msg != "" {
			EditDeferredResponse(e, msg)
			return
		}
	}

	// Execução comando
	err := e.Client().Rest.AddBan(*e.GuildID(), user.ID, deleteTime, rest.WithReason(reason))
	if err != nil {
		log.Error().Err(err).Str("component", "commandBan").Str("id", user.ID.String()).Msg("Erro ao banir membro.")
		EditDeferredResponse(e, ModerationError(err, "ERRO: Falha ao banir membro."))
		return
	}

	msg := "Membro foi banido com sucesso."
	if deleteTime > 0 {
		msg += fmt.Sprintf(" As mensagens enviadas desde <t:%d:f> foram apagadas.", time.Now().Add(-deleteTime).Unix())
	}
	EditDeferredResponse(e, msg)
}
