package commands

import (
	"NEEI-DiscordBot/internal/config"
	"net/url"
	"time"

	"github.com/bwmarrin/discordgo"
)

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

	// Detetamos o user a ser banido e a razão nas options
	user := i.ApplicationCommandData().Options[0].UserValue(s)
	reason := i.ApplicationCommandData().Options[1].StringValue()

	// Verifica se o ID de user a ser banido é o mesmo do User que invocou a interação
	if user.ID == i.Member.User.ID {
		EditDeferredResponse(s, i, "Não te podes banir a ti próprio.")
		return
	}

	if len(reason) <= 0 {
		EditDeferredResponse(s, i, "Não podes banir um membro sem razão")
		return
	}

	// Execução comando, sem apagar mensagens (a razão vai no header, que só aceita texto com encoding de URL)
	err := s.GuildBanCreate(i.GuildID, user.ID, 0, discordgo.WithAuditLogReason(url.PathEscape(reason)))
	if err != nil {
		EditDeferredResponse(s, i, "ERRO: Falha ao banir membro.")
		return
	}

	EditDeferredResponse(s, i, "Membro foi banido com sucesso.")
}
