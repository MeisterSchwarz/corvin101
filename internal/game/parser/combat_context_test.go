package parser_test

import (
	"corvin101/internal/game/events"
	"corvin101/internal/game/parser"
	"corvin101/internal/game/state"
	"testing"
)

func TestFirstMobBeforeLocalJoinInNextDuel(t *testing.T) {
	p, s := parser.New(), state.New()
	feed := func(lines ...string) {
		for _, line := range lines {
			for _, event := range p.Feed("11/29/26 19:42:50 " + line) {
				s.HandleEvent(event)
			}
		}
	}
	feed("Duel 3147478: MSG_CombatAdd(Local Player)", "Added participant 11858739 to duel 3147478", "Duel 3147478: MSG_CombatPhase(kPhase_Ended)")
	feed("Duel 3147478: MSG_CombatAdd(ME-GTAV01-WyrmBoss-150)", "Added participant 3157342 to duel 3147478")
	if s.Snapshot().Combat.Active || len(s.Snapshot().Combat.Participants) != 0 {
		t.Fatal("unconfirmed duel was published")
	}
	feed("Duel 3147478: MSG_CombatAdd(Local Player)", "My SubCircle: 4, OtherPart's SubCircle: 0", "Added participant 11858739 to duel 3147478", "My player was added to a combat.", "Duel 3147478: MSG_CombatPhase(kPhase_Planning)")
	participants := s.Snapshot().Combat.Participants
	for _, mob := range participants {
		if mob.ID == "3157342" && mob.Kind == events.ParticipantMob && mob.MobID == "ME-GTAV01-WyrmBoss-150" && mob.SubCircle == 0 {
			return
		}
	}
	t.Fatalf("first mob was not identified at join: %+v", participants)
}

func TestNearbyDuelCannotReplaceOrReactivateLocalCombat(t *testing.T) {
	p, s := parser.New(), state.New()
	feed := func(lines ...string) {
		for _, line := range lines {
			for _, ev := range p.Feed("11/15/26 20:15:18 " + line) {
				s.HandleEvent(ev)
			}
		}
	}
	join := func(id string) {
		feed("Duel "+id+": MSG_CombatAdd(Local Player)", "My SubCircle: 4, OtherPart's SubCircle: 0", "Added participant 11858739 to duel "+id, "My player was added to a combat.")
	}
	join("2497627")
	feed("CombatPlanningPhaseWindow::HandleEnterCombat() combatGid:2889059160960670811", "Duel 2497627: MSG_CombatPhase(kPhase_Execution)")
	foreign := func() {
		feed(
			"Duel 2497624: MSG_CombatAdd(AH_Octopus_Alien_A_01)",
			"My SubCircle: 0, OtherPart's SubCircle: 4",
			"Added participant 3053548 to duel 2497624",
			"Duel 2497624: MSG_CombatActions()",
			"---BEGIN DEBUGDUMPDUEL---",
			"Participant: ID 3053548, Team 1, Health 3465 Pips 1 PPips 1",
			"---END DEBUGDUMPDUEL---",
			"CombatResolver::ResolveCombatRound. Duel ID:2889059160960670808 Round:2 Caster:0 Spell:Wild Bolt",
			"EffectTargetPairList::ProcessTargets. Caster:0 Target:4 Effect:kDamage Param:3497")
	}
	foreign()
	if got := s.Snapshot(); got.Combat.ClientDuelID != "2497627" || !got.Combat.Active || got.Combat.LastSpell != nil || len(got.Combat.RecentEffects) != 0 {
		t.Fatalf("nearby duel replaced local combat: %+v", got.Combat)
	}
	feed("Duel 2497627: MSG_CombatPhase(kPhase_Planning)", "CombatResolver::ResolveCombatRound. Duel ID:2889059160960670811 Round:2 Caster:4 Spell:Fireblade")
	if s.Snapshot().Combat.LastSpell == nil {
		t.Fatal("own combat failed to resume after foreign block")
	}
	feed("Duel 2497627: MSG_CombatPhase(kPhase_Ended)")
	foreign()
	if got := s.Snapshot(); got.Combat.Active || got.Game.Mode != state.ModeRoaming || len(got.Combat.Participants) != 0 {
		t.Fatalf("foreign fight reactivated tracker: %+v", got)
	}
	join("2497700")
	if got := s.Snapshot(); !got.Combat.Active || got.Game.Mode != state.ModeBattle || got.Combat.ClientDuelID != "2497700" {
		t.Fatal("next local duel was blocked")
	}
}
