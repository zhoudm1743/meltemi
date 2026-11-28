package main

import (
	"math/rand"
	"strings"
	"testing"
)

// newGameRNG mirrors the RNG construction the game uses so spawn tests are
// deterministic.
func newGameRNG(seed int64) *rand.Rand { return rand.New(rand.NewSource(seed)) }

func TestNewHeroDefaults(t *testing.T) {
	h := NewHero("测试")
	if h.Level != 1 || h.HP != 100 || h.MaxHP != 100 || h.MP != 50 || h.MaxMP != 50 {
		t.Errorf("starting vitals = %+v, want level 1 with 100/100 HP and 50/50 MP", h)
	}
	if h.Attack != 12 || h.Defense != 5 || h.Gold != 50 || h.Potions != 2 || h.Scene != 0 {
		t.Errorf("starting stats = %+v, want attack 12 defense 5 gold 50 potions 2 scene 0", h)
	}
}

func TestExpToNext(t *testing.T) {
	if got := ExpToNext(1); got != 100 {
		t.Errorf("ExpToNext(1) = %d, want 100", got)
	}
	if got := ExpToNext(5); got != 500 {
		t.Errorf("ExpToNext(5) = %d, want 500", got)
	}
}

func TestSpawnMonsterDeterministicAndScaled(t *testing.T) {
	a := SpawnMonster(1, DifficultyNormal, newGameRNG(7))
	b := SpawnMonster(1, DifficultyNormal, newGameRNG(7))
	if a != b {
		t.Errorf("same seed spawned different monsters: %+v vs %+v", a, b)
	}
	if a.Name != "史莱姆" {
		t.Errorf("level 1 monster = %q, want 史莱姆", a.Name)
	}
	if got := SpawnMonster(9, DifficultyNormal, newGameRNG(7)); got.Name != "魔王" {
		t.Errorf("level 9 monster = %q, want 魔王", got.Name)
	}
	if got := SpawnMonster(99, DifficultyNormal, newGameRNG(7)); got.Name != "魔王" {
		t.Errorf("level 99 monster = %q, want clamped 魔王", got.Name)
	}
	for level := 1; level <= 12; level++ {
		m := SpawnMonster(level, DifficultyNormal, newGameRNG(int64(level)))
		if m.HP <= 0 || m.Attack <= 0 || m.ExpReward <= 0 {
			t.Errorf("level %d spawn has non-positive stats: %+v", level, m)
		}
	}
}

func TestSpawnMonsterDifficulty(t *testing.T) {
	easy := SpawnMonster(5, DifficultyEasy, newGameRNG(11))
	normal := SpawnMonster(5, DifficultyNormal, newGameRNG(11))
	hard := SpawnMonster(5, DifficultyHard, newGameRNG(11))
	if easy.MaxHP >= normal.MaxHP || normal.MaxHP >= hard.MaxHP {
		t.Errorf("HP by difficulty: easy %d normal %d hard %d, want ascending", easy.MaxHP, normal.MaxHP, hard.MaxHP)
	}
	if easy.Attack >= normal.Attack || normal.Attack >= hard.Attack {
		t.Errorf("attack by difficulty: easy %d normal %d hard %d, want ascending", easy.Attack, normal.Attack, hard.Attack)
	}
	if easy.GoldReward >= normal.GoldReward || normal.GoldReward >= hard.GoldReward {
		t.Errorf("rewards by difficulty: easy %d normal %d hard %d, want ascending", easy.GoldReward, normal.GoldReward, hard.GoldReward)
	}
	if hard.Defense <= normal.Defense {
		t.Errorf("hard defense %d should exceed normal %d", hard.Defense, normal.Defense)
	}
	if SpawnMonster(1, "手滑写错", newGameRNG(1)).MaxHP <= 0 {
		t.Error("unknown difficulty should fall back to normal scaling")
	}
}

func TestAutoPotionTriggersBelowThreshold(t *testing.T) {
	hero := NewHero("自动嗑药")
	hero.HP = 35
	hero.AutoPotion = true
	hero.PotionThreshold = 50
	hero.Potions = 1
	g := NewGame(hero, 3)
	exploreUntilBattle(t, g)
	g.Attack() // monster counters, HP is below 50%, auto potion must fire
	if g.Hero.Potions != 0 {
		t.Errorf("auto potion not consumed: potions %d", g.Hero.Potions)
	}
	if g.Hero.HP <= 35 {
		t.Errorf("auto potion did not heal: HP %d, want above 35", g.Hero.HP)
	}
}

func TestAutoPotionStaysQuietWhenOffOrHealthy(t *testing.T) {
	hero := NewHero("硬扛")
	hero.HP = 10
	hero.Potions = 3
	g := NewGame(hero, 4)
	if lines := g.maybeAutoPotion(); lines != nil {
		t.Errorf("auto potion while disabled = %v, want nil", lines)
	}
	hero.AutoPotion = true
	g.Hero = hero
	hero.HP = 90
	g.Hero = hero
	if lines := g.maybeAutoPotion(); lines != nil {
		t.Errorf("auto potion above threshold = %v, want nil", lines)
	}
}

func TestDieSetsFlagAndFee(t *testing.T) {
	hero := NewHero("送死")
	hero.HP, hero.Defense, hero.Gold = 1, 0, 100
	g := NewGame(hero, 6)
	exploreUntilBattle(t, g)
	for i := 0; i < 20 && g.InBattle(); i++ {
		g.Attack()
	}
	if !g.Died || g.DeathFee != 30 {
		t.Errorf("Died=%v DeathFee=%d, want true/30", g.Died, g.DeathFee)
	}
}

// exploreUntilBattle clicks explore until an encounter starts; the fixed
// seed makes the number of clicks deterministic.
func exploreUntilBattle(t *testing.T, g *Game) {
	t.Helper()
	for i := 0; i < 50 && !g.InBattle(); i++ {
		g.Explore()
	}
	if !g.InBattle() {
		t.Fatal("no battle after 50 explores")
	}
}

func TestExploreStartsBattleEventually(t *testing.T) {
	g := NewGame(NewHero("探索"), 1)
	exploreUntilBattle(t, g)
	if g.Battle.Monster.HP != g.Battle.Monster.MaxHP {
		t.Errorf("fresh monster HP %d != max %d", g.Battle.Monster.HP, g.Battle.Monster.MaxHP)
	}
	if lines := g.Explore(); len(lines) == 0 || !strings.Contains(lines[0], "战斗尚未结束") {
		t.Errorf("explore during battle = %v, want refusal", lines)
	}
}

func TestBattleWinPaysRewards(t *testing.T) {
	hero := NewHero("勇者")
	hero.Attack = 100 // one-shot the slime
	g := NewGame(hero, 2)
	exploreUntilBattle(t, g)
	gold, exp := g.Hero.Gold, g.Hero.Exp
	lines := g.Attack()
	if g.InBattle() {
		t.Fatalf("battle not over after a one-shot attack: %v", lines)
	}
	if g.Hero.Exp <= exp || g.Hero.Gold <= gold {
		t.Errorf("rewards missing: exp %d->%d gold %d->%d", exp, g.Hero.Exp, gold, g.Hero.Gold)
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "战胜") || !strings.Contains(joined, "经验") {
		t.Errorf("victory lines missing reward summary: %v", lines)
	}
}

func TestSkillConsumesMPAndHitsHarder(t *testing.T) {
	hero := NewHero("法师")
	g := NewGame(hero, 3)
	exploreUntilBattle(t, g)
	monsterHP := g.Battle.Monster.HP
	g.Skill()
	if g.Hero.MP != hero.MaxMP-10 {
		t.Errorf("MP after skill = %d, want %d", g.Hero.MP, hero.MaxMP-10)
	}
	if g.InBattle() && g.Battle.Monster.HP >= monsterHP {
		t.Errorf("skill dealt no damage: %d -> %d", monsterHP, g.Battle.Monster.HP)
	}
}

func TestSkillWithoutMPDoesNotConsumeTurn(t *testing.T) {
	hero := NewHero("空蓝")
	hero.MP = 5
	g := NewGame(hero, 4)
	exploreUntilBattle(t, g)
	hp := g.Battle.Monster.HP
	lines := g.Skill()
	if g.Battle.Monster.HP != hp || g.Battle.Round != 0 {
		t.Errorf("skill without MP consumed the turn: monster HP %d round %d", g.Battle.Monster.HP, g.Battle.Round)
	}
	if !strings.Contains(lines[0], "魔法不足") {
		t.Errorf("lines = %v, want 魔法不足", lines)
	}
}

func TestFleeEventuallySucceedsAndCanFail(t *testing.T) {
	hero := NewHero("脱战")
	hero.MaxHP, hero.HP = 100000, 100000
	g := NewGame(hero, 5)
	sawFail, sawFlee := false, false
	for i := 0; i < 100 && !(sawFail && sawFlee); i++ {
		if !g.InBattle() {
			exploreUntilBattle(t, g)
		}
		lines := g.Flee()
		joined := strings.Join(lines, "\n")
		if strings.Contains(joined, "逃跑失败") {
			sawFail = true
		}
		if strings.Contains(joined, "甩开") {
			sawFlee = true
		}
	}
	if !sawFail || !sawFlee {
		t.Errorf("over 100 flee attempts sawFail=%v sawFlee=%v, want both", sawFail, sawFlee)
	}
}

func TestHeroDeathRevivesInTown(t *testing.T) {
	hero := NewHero("送死")
	hero.HP, hero.Defense, hero.Gold = 1, 0, 100
	g := NewGame(hero, 6)
	exploreUntilBattle(t, g)
	for i := 0; i < 20 && g.InBattle(); i++ {
		g.Attack()
	}
	if g.InBattle() {
		t.Fatal("hero with 1 HP still fighting after 20 rounds")
	}
	if g.Hero.HP != g.Hero.MaxHP || g.Hero.MP != g.Hero.MaxMP {
		t.Errorf("after revive HP/MP = %d/%d, want full %d/%d",
			g.Hero.HP, g.Hero.MP, g.Hero.MaxHP, g.Hero.MaxMP)
	}
	if g.Hero.Gold != 70 {
		t.Errorf("after revive gold = %d, want 70 (30%% fee)", g.Hero.Gold)
	}
}

func TestAllocatePoint(t *testing.T) {
	g := NewGame(NewHero("加点"), 7)
	if lines := g.AllocatePoint("attack"); !strings.Contains(lines[0], "没有可用") {
		t.Errorf("allocate with 0 points = %v, want refusal", lines)
	}
	g.Hero.StatPoints = 2
	g.AllocatePoint("attack")
	if g.Hero.Attack != 14 || g.Hero.StatPoints != 1 {
		t.Errorf("after attack point: attack %d points %d, want 14/1", g.Hero.Attack, g.Hero.StatPoints)
	}
	g.AllocatePoint("hp")
	if g.Hero.MaxHP != 110 || g.Hero.HP != 110 || g.Hero.StatPoints != 0 {
		t.Errorf("after hp point: %+v, want maxhp/hp 110 and 0 points", g.Hero)
	}
	g.Hero.StatPoints = 1
	if lines := g.AllocatePoint("bogus"); !strings.Contains(lines[0], "未知属性") {
		t.Errorf("unknown stat = %v, want 未知属性", lines)
	}
	if g.Hero.StatPoints != 1 {
		t.Errorf("unknown stat consumed a point: %d left", g.Hero.StatPoints)
	}
}

func TestApplyLevelUpsAndSceneUnlock(t *testing.T) {
	g := NewGame(NewHero("冲级"), 8)
	g.Hero.Exp = 100 + 200 // exactly levels 1->2->3
	lines := g.applyLevelUps()
	if g.Hero.Level != 3 {
		t.Errorf("level = %d, want 3 (lines %v)", g.Hero.Level, lines)
	}
	if g.Hero.StatPoints != 10 {
		t.Errorf("stat points = %d, want 10", g.Hero.StatPoints)
	}
	if g.Hero.HP != g.Hero.MaxHP {
		t.Errorf("level-up did not restore HP: %d/%d", g.Hero.HP, g.Hero.MaxHP)
	}
	if g.Hero.Scene != 0 {
		t.Errorf("scene at level 3 = %d, want 0 (unlocks at 4)", g.Hero.Scene)
	}
	g.Hero.Exp = ExpToNext(3)
	g.applyLevelUps()
	if g.Hero.Scene != 1 || scenes[g.Hero.Scene] != "幽暗森林" {
		t.Errorf("scene at level 4 = %d (%v), want 1 幽暗森林", g.Hero.Scene, scenes)
	}
}

func TestRestAndPotion(t *testing.T) {
	hero := NewHero("休整")
	hero.HP, hero.MP, hero.Gold = 40, 10, 100
	g := NewGame(hero, 9)
	lines := g.Rest()
	if g.Hero.HP != g.Hero.MaxHP || g.Hero.MP != g.Hero.MaxMP {
		t.Errorf("rest did not restore: %d/%d", g.Hero.HP, g.Hero.MP)
	}
	if g.Hero.Gold != 90 {
		t.Errorf("rest cost: gold = %d, want 90", g.Hero.Gold)
	}
	if !strings.Contains(lines[0], "休息") {
		t.Errorf("rest lines = %v", lines)
	}

	hero2 := NewHero("穷鬼")
	hero2.HP, hero2.Gold = 40, 5
	g2 := NewGame(hero2, 10)
	if lines := g2.Rest(); !strings.Contains(lines[0], "金币不足") {
		t.Errorf("broke rest = %v, want 金币不足", lines)
	}

	hero3 := NewHero("嗑药")
	hero3.HP, hero3.Potions = 10, 1
	g3 := NewGame(hero3, 11)
	g3.DrinkPotion()
	if g3.Hero.HP != 60 || g3.Hero.Potions != 0 {
		t.Errorf("after potion HP %d potions %d, want 60/0", g3.Hero.HP, g3.Hero.Potions)
	}
	if lines := g3.DrinkPotion(); !strings.Contains(lines[0], "没有药水") {
		t.Errorf("empty potion = %v, want 没有药水", lines)
	}
}
