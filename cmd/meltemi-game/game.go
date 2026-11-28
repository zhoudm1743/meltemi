package main

import (
	"fmt"
	"math/rand"
)

// scenes are unlocked in order as the hero levels up; the index is persisted
// as Character.Scene.
var scenes = []string{"新手村", "幽暗森林", "荒废矿洞", "魔王城"}

// Hero is the in-memory character state. The UI reads it directly and the
// store maps it to a Character row; it owns no resources and is a plain
// value so snapshots are trivial.
type Hero struct {
	Name       string
	Level      int
	Exp        int
	HP         int
	MaxHP      int
	MP         int
	MaxMP      int
	Attack     int
	Defense    int
	Gold       int
	Potions    int
	StatPoints int
	Scene      int

	// Settings, persisted alongside the vitals.
	Difficulty      string // 简单 / 普通 / 困难
	AutoPotion      bool   // drink a potion automatically when HP drops below the threshold
	PotionThreshold int    // HP percentage that triggers AutoPotion
	Theme           string // light / dark
}

// Difficulty names and themes are stored as plain strings so old saves and
// hand-edited rows degrade to the defaults instead of failing.
const (
	DifficultyEasy   = "简单"
	DifficultyNormal = "普通"
	DifficultyHard   = "困难"

	ThemeLight = "light"
	ThemeDark  = "dark"
)

// normalizeHeroSettings fills zero values from older saves with the defaults.
func normalizeHeroSettings(h *Hero) {
	if h.Difficulty == "" {
		h.Difficulty = DifficultyNormal
	}
	if h.PotionThreshold <= 0 {
		h.PotionThreshold = 30
	}
	if h.Theme == "" {
		h.Theme = ThemeLight
	}
}

// NewHero is the level-1 starting state every registration begins with.
func NewHero(name string) Hero {
	return Hero{
		Name: name, Level: 1,
		HP: 100, MaxHP: 100, MP: 50, MaxMP: 50,
		Attack: 12, Defense: 5, Gold: 50, Potions: 2,
		Difficulty: DifficultyNormal, PotionThreshold: 30, Theme: ThemeLight,
	}
}

// ExpToNext is the experience needed to advance from level to level+1.
func ExpToNext(level int) int { return 100 * level }

// sceneForLevel keeps the unlocked scene in step with the hero's level.
func sceneForLevel(level int) int {
	idx := (level - 1) / 3
	if idx >= len(scenes) {
		idx = len(scenes) - 1
	}
	if idx < 0 {
		idx = 0
	}
	return idx
}

// Monster is one battle opponent. Rewards are fixed at spawn time so the
// UI can show them before the fight ends.
type Monster struct {
	Name       string
	Level      int
	HP         int
	MaxHP      int
	Attack     int
	Defense    int
	ExpReward  int
	GoldReward int
}

// monsterTable rows unlock every two hero levels; stats vary ±10% at spawn.
var monsterTable = []struct {
	name                  string
	hp, atk, def          int
	expReward, goldReward int
}{
	{"史莱姆", 40, 6, 1, 25, 12},
	{"野狼", 60, 10, 3, 40, 20},
	{"骷髅兵", 90, 14, 6, 65, 35},
	{"暗影法师", 130, 20, 8, 95, 60},
	{"魔王", 220, 28, 12, 200, 200},
}

// SpawnMonster picks the table row for the hero's level, applies the ±10%
// variance through the game's RNG and scales the result by difficulty.
func SpawnMonster(heroLevel int, difficulty string, rng *rand.Rand) Monster {
	idx := (heroLevel - 1) / 2
	if idx >= len(monsterTable) {
		idx = len(monsterTable) - 1
	}
	if idx < 0 {
		idx = 0
	}
	t := monsterTable[idx]
	vary := func(v int) int {
		if v <= 1 {
			return v
		}
		spread := v / 5
		return v - spread/2 + rng.Intn(spread+1)
	}
	hp := vary(t.hp)
	m := Monster{
		Name: t.name, Level: heroLevel,
		HP: hp, MaxHP: hp,
		Attack: vary(t.atk), Defense: t.def,
		ExpReward: t.expReward, GoldReward: t.goldReward,
	}
	switch difficulty {
	case DifficultyEasy:
		m.MaxHP = m.MaxHP * 85 / 100
		m.HP = m.MaxHP
		m.Attack = m.Attack * 3 / 4
		m.ExpReward = m.ExpReward * 9 / 10
		m.GoldReward = m.GoldReward * 9 / 10
	case DifficultyHard:
		m.MaxHP = m.MaxHP * 6 / 5
		m.HP = m.MaxHP
		m.Attack = m.Attack * 5 / 4
		m.Defense += 2
		m.ExpReward = m.ExpReward * 13 / 10
		m.GoldReward = m.GoldReward * 13 / 10
	}
	if m.Attack < 1 {
		m.Attack = 1
	}
	return m
}

// Battle is one in-progress fight; the UI shows its modal while Battle is
// non-nil on the Game.
type Battle struct {
	Monster Monster
	Round   int
}

// Game bundles the hero, the live battle and the RNG. Every action returns
// the log lines it produced; the Game never touches the UI or the database.
// Died/DeathFee report the most recent death so the UI can show a modal;
// the UI resets them after presenting.
type Game struct {
	Hero     Hero
	Battle   *Battle
	Died     bool
	DeathFee int
	rng      *rand.Rand
}

// NewGame seeds the RNG; the smoke run passes a fixed seed so its script
// sees a deterministic event sequence.
func NewGame(hero Hero, seed int64) *Game {
	return &Game{Hero: hero, rng: rand.New(rand.NewSource(seed))}
}

// InBattle reports whether an encounter is live.
func (g *Game) InBattle() bool { return g.Battle != nil }

// Explore rolls the encounter table: battles start a Battle, the rest are
// instant events. It is unavailable while a battle runs.
func (g *Game) Explore() []string {
	if g.InBattle() {
		return []string{"战斗尚未结束，先解决眼前的敌人！"}
	}
	roll := g.rng.Intn(100)
	switch {
	case roll < 55:
		m := SpawnMonster(g.Hero.Level, g.Hero.Difficulty, g.rng)
		g.Battle = &Battle{Monster: m}
		return []string{fmt.Sprintf("遭遇了 %s（HP %d）！战斗开始。", m.Name, m.MaxHP)}
	case roll < 73:
		gold := 10 + g.Hero.Level*5 + g.rng.Intn(10)
		g.Hero.Gold += gold
		return []string{fmt.Sprintf("发现一个宝箱，获得 %d 金币。", gold)}
	case roll < 85:
		g.Hero.Potions++
		return []string{"在草丛里捡到一瓶治疗药水。"}
	case roll < 95:
		heal := g.Hero.MaxHP * 3 / 10
		g.Hero.HP = min(g.Hero.HP+heal, g.Hero.MaxHP)
		return []string{fmt.Sprintf("路过清泉，恢复了 %d 点生命。", heal)}
	default:
		dmg := g.Hero.MaxHP / 10
		g.Hero.HP -= dmg
		lines := []string{fmt.Sprintf("踩中了陷阱，损失 %d 点生命！", dmg)}
		if g.Hero.HP <= 0 {
			lines = append(lines, g.die()...)
		} else {
			lines = append(lines, g.maybeAutoPotion()...)
		}
		return lines
	}
}

// Attack exchanges one round of blows. The battle ends when either side
// drops; a hero death revives the hero in town.
func (g *Game) Attack() []string {
	if !g.InBattle() {
		return []string{"没有敌人，先探索寻找对手。"}
	}
	b := g.Battle
	b.Round++
	dmg := g.heroDamage(g.Hero.Attack, b.Monster.Defense)
	b.Monster.HP -= dmg
	lines := []string{fmt.Sprintf("第 %d 回合：你挥剑造成 %d 点伤害（%s HP %d/%d）。",
		b.Round, dmg, b.Monster.Name, max(b.Monster.HP, 0), b.Monster.MaxHP)}
	if b.Monster.HP <= 0 {
		return append(lines, g.winBattle()...)
	}
	return append(lines, g.monsterCounter()...)
}

// Skill costs 10 MP and hits harder; without enough MP the turn is not
// consumed.
func (g *Game) Skill() []string {
	if !g.InBattle() {
		return []string{"没有敌人，技能无处施展。"}
	}
	const cost = 10
	if g.Hero.MP < cost {
		return []string{fmt.Sprintf("魔法不足（需要 %d 点），无法释放技能。", cost)}
	}
	g.Hero.MP -= cost
	b := g.Battle
	b.Round++
	dmg := g.heroDamage(g.Hero.Attack*18/10, b.Monster.Defense)
	b.Monster.HP -= dmg
	lines := []string{fmt.Sprintf("第 %d 回合：烈焰斩！造成 %d 点伤害（%s HP %d/%d）。",
		b.Round, dmg, b.Monster.Name, max(b.Monster.HP, 0), b.Monster.MaxHP)}
	if b.Monster.HP <= 0 {
		return append(lines, g.winBattle()...)
	}
	return append(lines, g.monsterCounter()...)
}

// Flee ends the battle on a successful roll; on failure the monster gets a
// free hit.
func (g *Game) Flee() []string {
	if !g.InBattle() {
		return []string{"现在不是逃跑的时候。"}
	}
	if g.rng.Intn(100) < 60 {
		name := g.Battle.Monster.Name
		g.Battle = nil
		return []string{fmt.Sprintf("你成功甩开了 %s。", name)}
	}
	return append([]string{"逃跑失败！"}, g.monsterCounter()...)
}

// DrinkPotion heals half of MaxHP and consumes one potion.
func (g *Game) DrinkPotion() []string {
	if g.Hero.Potions <= 0 {
		return []string{"没有药水了，去探索碰碰运气吧。"}
	}
	if g.Hero.HP >= g.Hero.MaxHP {
		return []string{"生命已满，无需喝药。"}
	}
	g.Hero.Potions--
	heal := g.Hero.MaxHP / 2
	g.Hero.HP = min(g.Hero.HP+heal, g.Hero.MaxHP)
	return []string{fmt.Sprintf("喝下治疗药水，恢复 %d 点生命（HP %d/%d）。", heal, g.Hero.HP, g.Hero.MaxHP)}
}

// Rest at the inn restores HP and MP for a level-scaled fee.
func (g *Game) Rest() []string {
	if g.InBattle() {
		return []string{"战斗中无法休息！"}
	}
	cost := 10 * g.Hero.Level
	if g.Hero.HP >= g.Hero.MaxHP && g.Hero.MP >= g.Hero.MaxMP {
		return []string{"状态已满，不需要休息。"}
	}
	if g.Hero.Gold < cost {
		return []string{fmt.Sprintf("住店需要 %d 金币，你的金币不足。", cost)}
	}
	g.Hero.Gold -= cost
	g.Hero.HP, g.Hero.MP = g.Hero.MaxHP, g.Hero.MaxMP
	return []string{fmt.Sprintf("在旅店休息了一夜，花费 %d 金币，状态全满。", cost)}
}

// AllocatePoint spends one stat point. stat is one of "attack", "defense",
// "hp" or "mp".
func (g *Game) AllocatePoint(stat string) []string {
	if g.Hero.StatPoints <= 0 {
		return []string{"没有可用的属性点，升级后再来。"}
	}
	var line string
	switch stat {
	case "attack":
		g.Hero.Attack += 2
		line = fmt.Sprintf("攻击 +2（当前 %d）", g.Hero.Attack)
	case "defense":
		g.Hero.Defense++
		line = fmt.Sprintf("防御 +1（当前 %d）", g.Hero.Defense)
	case "hp":
		g.Hero.MaxHP += 10
		g.Hero.HP += 10
		line = fmt.Sprintf("生命上限 +10（当前 %d）", g.Hero.MaxHP)
	case "mp":
		g.Hero.MaxMP += 5
		g.Hero.MP += 5
		line = fmt.Sprintf("魔法上限 +5（当前 %d）", g.Hero.MaxMP)
	default:
		return []string{fmt.Sprintf("未知属性 %q。", stat)}
	}
	g.Hero.StatPoints--
	return []string{line}
}

// heroDamage is attack minus defense with ±2 variance, always at least 1.
func (g *Game) heroDamage(attack, defense int) int {
	return max(1, attack-defense+g.rng.Intn(5)-2)
}

// monsterCounter applies the monster's retaliation, any auto-potion trigger
// and hero death.
func (g *Game) monsterCounter() []string {
	b := g.Battle
	dmg := max(1, b.Monster.Attack-g.Hero.Defense+g.rng.Intn(5)-2)
	g.Hero.HP -= dmg
	lines := []string{fmt.Sprintf("%s 反击造成 %d 点伤害（你的 HP %d/%d）。",
		b.Monster.Name, dmg, max(g.Hero.HP, 0), g.Hero.MaxHP)}
	if g.Hero.HP <= 0 {
		return append(lines, g.die()...)
	}
	return append(lines, g.maybeAutoPotion()...)
}

// maybeAutoPotion drinks a potion when the setting is on and HP fell below
// the configured percentage.
func (g *Game) maybeAutoPotion() []string {
	if !g.Hero.AutoPotion || g.Hero.Potions <= 0 {
		return nil
	}
	if g.Hero.HP*100 >= g.Hero.MaxHP*g.Hero.PotionThreshold {
		return nil
	}
	g.Hero.Potions--
	heal := g.Hero.MaxHP / 2
	g.Hero.HP = min(g.Hero.HP+heal, g.Hero.MaxHP)
	return []string{fmt.Sprintf("自动喝药：恢复 %d 点生命（HP %d/%d）。", heal, g.Hero.HP, g.Hero.MaxHP)}
}

// winBattle pays out rewards, clears the battle and applies level-ups.
func (g *Game) winBattle() []string {
	b := g.Battle
	g.Battle = nil
	g.Hero.Exp += b.Monster.ExpReward
	g.Hero.Gold += b.Monster.GoldReward
	lines := []string{fmt.Sprintf("战胜了 %s！获得 %d 经验、%d 金币。",
		b.Monster.Name, b.Monster.ExpReward, b.Monster.GoldReward)}
	return append(lines, g.applyLevelUps()...)
}

// applyLevelUps consumes pending experience; each level grants 5 stat
// points, small automatic growth and a full restore.
func (g *Game) applyLevelUps() []string {
	var lines []string
	for g.Hero.Exp >= ExpToNext(g.Hero.Level) {
		g.Hero.Exp -= ExpToNext(g.Hero.Level)
		g.Hero.Level++
		g.Hero.StatPoints += 5
		g.Hero.MaxHP += 8
		g.Hero.MaxMP += 4
		g.Hero.HP, g.Hero.MP = g.Hero.MaxHP, g.Hero.MaxMP
		lines = append(lines, fmt.Sprintf("升级！达到 %d 级：生命魔法全满，获得 5 属性点（生命上限 +8、魔法上限 +4）。", g.Hero.Level))
	}
	if next := sceneForLevel(g.Hero.Level); next > g.Hero.Scene {
		g.Hero.Scene = next
		lines = append(lines, fmt.Sprintf("新的区域解锁：%s！", scenes[next]))
	}
	return lines
}

// die revives the hero in town at the cost of 30% of the gold on hand and
// flags the death so the UI can present it.
func (g *Game) die() []string {
	loss := g.Hero.Gold * 3 / 10
	g.Hero.Gold -= loss
	g.Hero.HP, g.Hero.MP = g.Hero.MaxHP, g.Hero.MaxMP
	g.Battle = nil
	g.Died = true
	g.DeathFee = loss
	return []string{fmt.Sprintf("你倒下了……被好心人抬回新手村，医药费 %d 金币。生命魔法已恢复。", loss)}
}
