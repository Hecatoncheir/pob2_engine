package grpcapi

import (
	"github.com/Hecatoncheir/pob2_engine/internal/application"
	"github.com/Hecatoncheir/pob2_engine/internal/buildinfo"
	"github.com/Hecatoncheir/pob2_engine/internal/maintenance"
)

func serverCapabilities(commands application.Commands, storageMode string) []string {
	names := buildinfo.Capabilities()
	names = append(names, "server.events", "ui.bridge", maintenance.UpdateCapability, maintenance.DoctorCapability)
	if _, ok := commands.(application.Events); ok {
		names = append(names, "session.events")
	}
	if storageMode == "disk" {
		names = append(names, "session.persistence")
	}
	for _, group := range commandCapabilities {
		if group.available(commands) {
			names = append(names, group.names...)
		}
	}
	return names
}

type capabilityGroup struct {
	available func(application.Commands) bool
	names     []string
}

func whenImplemented[T any](names ...string) capabilityGroup {
	available := func(commands application.Commands) bool {
		_, ok := commands.(T)
		return ok
	}
	return capabilityGroup{available: available, names: names}
}

func whenReported[T any](supported func(T) bool, names ...string) capabilityGroup {
	available := func(commands application.Commands) bool {
		provider, ok := commands.(T)
		return ok && supported(provider)
	}
	return capabilityGroup{available: available, names: names}
}

var commandCapabilities = []capabilityGroup{
	whenImplemented[application.BuildCommands](
		"build.import", "build.edit", "build.add_support", "build.calculate", "build.compare", "build.export", "calculation.progress",
	),
	whenImplemented[*application.Service]("build.notes"),
	whenReported(application.HistoryReader.SupportsBuildHistory, "build.history"),
	whenReported(progressionSupport.SupportsProgression, "build.progression"),
	whenReported(application.LibraryReader.SupportsLibraryMetadata, "library.metadata"),
	whenImplemented[application.CatalogCommands]("catalog.search", "build.preview_support"),
	whenReported(equipmentPreviewSupport.SupportsEquipmentPreview,
		"build.equipment_preview", "build.equipment_existing",
	),
	whenReported(equipmentDetailsSupport.SupportsEquipmentDetails, "build.equipment_details"),
	whenReported(treePreviewSupport.SupportsTreePreview,
		"build.tree_preview", "build.tree_attributes", "build.tree_allocation_modes", "build.tree_sockets",
	),
	whenReported(jewelPreviewSupport.SupportsJewelPreview, "build.tree_jewels"),
	whenReported(treeSpecsSupport.SupportsTreeSpecs, "build.tree_specs"),
	whenReported(treeClassSupport.SupportsTreeClass, "build.tree_class"),
	whenReported(skillChoiceSupport.SupportsSkillChoice, "build.skill_choice"),
	whenReported(skillGroupSupport.SupportsSkillGroup, "build.skill_group"),
	whenReported(treeGeometrySupport.SupportsTreeGeometry, "build.tree_geometry"),
	whenReported(treeTooltipSupport.SupportsTreeTooltip, "build.tree_tooltip", "build.tree_hover"),
	whenReported(buildReportSupport.SupportsBuildReport, "build.report"),
	whenReported(treePowerSupport.SupportsTreePower, "build.tree_power", "build.tree_power_watch"),
	whenReported(treeTextureSupport.SupportsTreeTexture, "build.tree_textures"),
	whenReported(treeTextureBatchSupport.SupportsTreeTextureBatch, "build.tree_textures_batch"),
	whenReported(application.BuildFactory.SupportsBuildFactory, "build.create", "build.import_character"),
	whenReported(originalCatalog.SupportsOriginalCatalog, "catalog.original"),
	whenReported(application.CompatibleSupportsCommands.SupportsCompatibility, "catalog.compatible_supports"),
	whenReported(application.CompareSupportsCommands.CanCompareSupports, "catalog.compare_supports"),
}

type (
	progressionSupport      interface{ SupportsProgression() bool }
	equipmentPreviewSupport interface{ SupportsEquipmentPreview() bool }
	equipmentDetailsSupport interface{ SupportsEquipmentDetails() bool }
	treePreviewSupport      interface{ SupportsTreePreview() bool }
	jewelPreviewSupport     interface{ SupportsJewelPreview() bool }
	treeSpecsSupport        interface{ SupportsTreeSpecs() bool }
	treeClassSupport        interface{ SupportsTreeClass() bool }
	skillChoiceSupport      interface{ SupportsSkillChoice() bool }
	skillGroupSupport       interface{ SupportsSkillGroup() bool }
	treeGeometrySupport     interface{ SupportsTreeGeometry() bool }
	treeTooltipSupport      interface{ SupportsTreeTooltip() bool }
	buildReportSupport      interface{ SupportsBuildReport() bool }
	treePowerSupport        interface{ SupportsTreePower() bool }
	treeTextureSupport      interface{ SupportsTreeTexture() bool }
	treeTextureBatchSupport interface{ SupportsTreeTextureBatch() bool }
)
