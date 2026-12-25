package commands

import (
	"NEEI-DiscordBot/internal/moderation"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

// Respostas dos comandos de moderação quando o membro não pode ser castigado
const (
	msgHigherRank   = "Não podes fazer isto a um membro com um cargo igual ou superior ao teu."
	msgNotInServer  = "Esse membro não está no servidor."
	msgRankFailed   = "ERRO: Não foi possível verificar os cargos. Tenta novamente."
	msgBotForbidden = "O bot não tem permissão para isto. O cargo dele tem de estar acima dos cargos do membro."
)

// checkRank devolve uma mensagem de erro se quem usou o comando não estiver acima do membro.
// O Discord só compara o membro com o cargo do bot, por isso esta verificação é nossa.
func checkRank(e *events.ApplicationCommandInteractionCreate, target discord.ResolvedMember) string {
	guild, err := e.Client().Rest.GetGuild(*e.GuildID(), false)
	if err != nil {
		log.Error().Err(err).Str("component", "checkRank").Msg("Erro ao ler os cargos do servidor.")
		return msgRankFailed
	}

	positions := make(map[snowflake.ID]int, len(guild.Roles))
	for _, role := range guild.Roles {
		positions[role.ID] = role.Position
	}

	actorRank := moderation.NewRank(e.User().ID == guild.OwnerID, e.Member().RoleIDs, positions)
	targetRank := moderation.NewRank(target.User.ID == guild.OwnerID, target.RoleIDs, positions)
	if !actorRank.Above(targetRank) {
		return msgHigherRank
	}
	return ""
}

// moderationError explica a recusa do Discord, ou devolve a mensagem dada se a causa não for conhecida
func moderationError(err error, fallback string) string {
	switch {
	case rest.IsJSONErrorCode(err, rest.JSONErrorCodeLackPermissionsToPerformAction, rest.JSONErrorCodeMissingAccess):
		return msgBotForbidden
	case rest.IsJSONErrorCode(err, rest.JSONErrorCodeUnknownMember):
		return msgNotInServer
	default:
		return fallback
	}
}
