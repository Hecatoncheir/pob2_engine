package engine

const moltenCrashAction = "MoltenCrashPlayer"

func moltenCrashWeapon(main equipment) bool {
	return main.isNamedUnique("Metadata/Items/Weapons/TwoHandWeapons/Talismans/Talisman3Endgame", "Fury of the King", "Ярость Хозяина")
}
