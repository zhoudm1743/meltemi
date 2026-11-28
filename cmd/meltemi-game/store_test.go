package main

import (
	"errors"
	"path/filepath"
	"testing"
)

// openTestStore gives each test its own database file under t.TempDir.
func openTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func TestRegisterLoginRoundTrip(t *testing.T) {
	store := openTestStore(t)

	user, err := store.Register("勇者小明", "secret-pw")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if user.ID == 0 || user.Username != "勇者小明" {
		t.Errorf("registered user = %+v", user)
	}
	if user.PasswordHash == "" || user.PasswordHash == "secret-pw" {
		t.Error("password stored in plain text or empty")
	}

	if _, err := store.Login("勇者小明", "secret-pw"); err != nil {
		t.Errorf("Login with correct password: %v", err)
	}
	if _, err := store.Login("勇者小明", "wrong-pw"); !errors.Is(err, ErrBadCredentials) {
		t.Errorf("Login with wrong password = %v, want ErrBadCredentials", err)
	}
	if _, err := store.Login("不存在", "secret-pw"); !errors.Is(err, ErrNoAccount) {
		t.Errorf("Login with unknown user = %v, want ErrNoAccount", err)
	}
	if _, err := store.Register("勇者小明", "other-pw"); !errors.Is(err, ErrUsernameTaken) {
		t.Errorf("duplicate Register = %v, want ErrUsernameTaken", err)
	}
}

func TestRegisterValidation(t *testing.T) {
	store := openTestStore(t)
	for _, tc := range []struct{ name, user, pw string }{
		{"short user", "a", "secret-pw"},
		{"long user", "这个账号名字实在是太长太长太长太长了", "secret-pw"},
		{"short pw", "正常账号", "abc"},
	} {
		if _, err := store.Register(tc.user, tc.pw); err == nil {
			t.Errorf("%s: Register(%q, %q) succeeded, want validation error", tc.name, tc.user, tc.pw)
		}
	}
	var count int64
	if err := store.db.Model(&User{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("validation failures created %d users", count)
	}
}

func TestRegisterCreatesInitialCharacter(t *testing.T) {
	store := openTestStore(t)
	user, err := store.Register("带存档", "secret-pw")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	ch, err := store.LoadCharacter(user.ID)
	if err != nil {
		t.Fatalf("LoadCharacter: %v", err)
	}
	want := NewHero("带存档")
	if ch.Name != want.Name || ch.Level != want.Level || ch.HP != want.HP || ch.Gold != want.Gold {
		t.Errorf("initial character = %+v, want hero defaults %+v", ch, want)
	}
	if _, err := store.LoadCharacter(9999); !errors.Is(err, ErrNoCharacter) {
		t.Errorf("LoadCharacter(9999) = %v, want ErrNoCharacter", err)
	}
}

func TestSaveLoadCharacterRoundTrip(t *testing.T) {
	store := openTestStore(t)
	user, err := store.Register("存档人", "secret-pw")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	hero := NewHero("存档人")
	hero.Level, hero.Exp = 5, 230
	hero.HP, hero.MP = 77, 33
	hero.Attack, hero.Defense = 30, 12
	hero.Gold, hero.Potions, hero.StatPoints, hero.Scene = 456, 4, 7, 1

	ch := characterFromHero(user.ID, hero)
	if err := store.SaveCharacter(&ch); err != nil {
		t.Fatalf("SaveCharacter: %v", err)
	}
	loaded, err := store.LoadCharacter(user.ID)
	if err != nil {
		t.Fatalf("LoadCharacter: %v", err)
	}
	if got := heroFromCharacter(loaded); got != hero {
		t.Errorf("round trip hero = %+v, want %+v", got, hero)
	}

	// A second save updates the same row instead of inserting.
	hero.Gold = 999
	ch = characterFromHero(user.ID, hero)
	if err := store.SaveCharacter(&ch); err != nil {
		t.Fatalf("second SaveCharacter: %v", err)
	}
	var count int64
	if err := store.db.Model(&Character{}).Where("user_id = ?", user.ID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("character rows for user = %d, want 1 (upsert)", count)
	}
	loaded, err = store.LoadCharacter(user.ID)
	if err != nil {
		t.Fatalf("LoadCharacter after update: %v", err)
	}
	if loaded.Gold != 999 {
		t.Errorf("gold after update = %d, want 999", loaded.Gold)
	}
}

func TestSaveCharacterRequiresUser(t *testing.T) {
	store := openTestStore(t)
	ch := characterFromHero(0, NewHero("无主"))
	if err := store.SaveCharacter(&ch); err == nil {
		t.Error("SaveCharacter with UserID 0 succeeded, want error")
	}
}

func TestOldSaveWithoutSettingsGetsDefaults(t *testing.T) {
	// A row written before the settings columns existed has zero values;
	// loading must fill the documented defaults.
	h := heroFromCharacter(&Character{UserID: 1, Name: "老存档", Level: 3})
	if h.Difficulty != DifficultyNormal || h.PotionThreshold != 30 || h.Theme != ThemeLight {
		t.Errorf("defaults = %q/%d/%q, want %q/30/%q",
			h.Difficulty, h.PotionThreshold, h.Theme, DifficultyNormal, ThemeLight)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	store := openTestStore(t)
	user, err := store.Register("设置怪", "secret-pw")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	hero := NewHero("设置怪")
	hero.Difficulty = DifficultyHard
	hero.AutoPotion = true
	hero.PotionThreshold = 65
	hero.Theme = ThemeDark
	ch := characterFromHero(user.ID, hero)
	if err := store.SaveCharacter(&ch); err != nil {
		t.Fatalf("SaveCharacter: %v", err)
	}
	loaded, err := store.LoadCharacter(user.ID)
	if err != nil {
		t.Fatalf("LoadCharacter: %v", err)
	}
	if got := heroFromCharacter(loaded); got != hero {
		t.Errorf("settings round trip = %+v, want %+v", got, hero)
	}
}
