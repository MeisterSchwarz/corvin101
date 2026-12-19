package parser

import (
	"corvin101/internal/game/events"
	"regexp"
	"strings"
	"time"
)

type preJoinParticipants struct {
	parser Parser
	events []events.Event
	at     time.Time
}

// A new duel can log its first mob before the local player's join. Parse
// that add in isolation and publish it only once the same duel is confirmed.
func (p *Parser) rememberPreJoinParticipant(line string, at time.Time) {
	if match := combatAddRe.FindStringSubmatch(line); match != nil {
		if !p.localDuelEnded {
			return
		}
		if p.preJoin == nil || p.preJoin.parser.currentClientDuelID != match[1] || at.Sub(p.preJoin.at) > 5*time.Second || at.Before(p.preJoin.at) {
			p.preJoin = &preJoinParticipants{}
		}
		p.preJoin.at = at
		p.preJoin.parser.parseCombatAdd(line, at)
		return
	}
	if p.preJoin == nil || at.Sub(p.preJoin.at) > 5*time.Second || at.Before(p.preJoin.at) {
		return
	}
	candidate := &p.preJoin.parser
	if candidate.pendingParticipant == nil {
		return
	}
	if match := participantAddedRe.FindStringSubmatch(line); match != nil && match[2] != candidate.currentClientDuelID {
		return
	}
	if mapped, ok := candidate.parseSubCircle(line, at); ok {
		p.preJoin.events = append(p.preJoin.events, mapped...)
	} else if added, ok := candidate.parseParticipantAdded(line, at); ok {
		p.preJoin.events = append(p.preJoin.events, added...)
	}
}

func (p *Parser) takePreJoinParticipants(at time.Time) []events.Event {
	queued := p.preJoin
	p.preJoin = nil
	if queued == nil || queued.parser.currentClientDuelID != p.localDuelID || at.Before(queued.at) || at.Sub(queued.at) > 5*time.Second {
		return nil
	}
	p.unmappedParticipants = queued.parser.unmappedParticipants
	return queued.events
}

var clientDuelContextRe = regexp.MustCompile(`(?:Duel (\d+):|\bduel (\d+)\b)`)
var localResolverContextRe = regexp.MustCompile(`HandleEnterCombat\(\) combatGid:(\d+)`)

// Nearby duels also log adds, numeric dumps, spells and effects. Bind to the
// explicit local-player add and preserve that ownership after its duel ends.
func (p *Parser) acceptCombatContext(line string) bool {
	if match := combatAddRe.FindStringSubmatch(line); match != nil && strings.TrimSpace(match[2]) == "Local Player" {
		if p.currentClientDuelID != match[1] || p.localDuelEnded {
			p.pendingParticipant = nil
			p.unmappedParticipants = nil
			p.duelDump = nil
			p.resetRecovery()
		}
		p.localDuelID, p.currentClientDuelID = match[1], match[1]
		p.localResolverID = ""
		p.localDuelEnded, p.foreignCombat = false, false
		return true
	}
	// Keep pre-join recovery available: some clients log the roster first.
	if p.localDuelID == "" {
		return true
	}
	if match := clientDuelContextRe.FindStringSubmatch(line); match != nil {
		id := match[1]
		if id == "" {
			id = match[2]
		}
		p.foreignCombat = id != p.localDuelID
	}
	if match := resolveCombatRoundRe.FindStringSubmatch(line); match != nil {
		if p.localResolverID != "" {
			p.foreignCombat = match[1] != p.localResolverID
		} else if !p.foreignCombat && !p.localDuelEnded {
			p.localResolverID = match[1]
		}
	}
	if p.foreignCombat || p.localDuelEnded {
		return false
	}
	if match := localResolverContextRe.FindStringSubmatch(line); match != nil {
		p.localResolverID = match[1]
	}
	return true
}
