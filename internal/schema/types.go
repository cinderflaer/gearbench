package schema

import "math"

// Direction represents shaft rotation direction viewed from +Z.
type Direction string

const (
	DirCCW Direction = "CCW"
	DirCW  Direction = "CW"
)

// Sign returns +1 for CCW and -1 for CW (0 if invalid).
func (d Direction) Sign() float64 {
	switch d {
	case DirCCW:
		return 1.0
	case DirCW:
		return -1.0
	default:
		return 0.0
	}
}

// DirectionFromSigned returns CCW for >= 0 and CW for < 0.
func DirectionFromSigned(rpm float64) Direction {
	if rpm < 0 {
		return DirCW
	}
	return DirCCW
}

// Tier represents benchmark difficulty tier (1..5).
type Tier int

const (
	TierSingleStage        Tier = 1
	TierObstacleRouting    Tier = 2
	TierCompoundReduction  Tier = 3
	TierBranchedOutputs    Tier = 4
	TierTightIndustrial    Tier = 5
	TierLabyrinthCorridor  Tier = 6
	TierForceBalanced      Tier = 7
	TierFrontierIndustrial Tier = 8
)

// TierName returns the canonical slug for a tier.
func (t Tier) Name() string {
	switch t {
	case TierSingleStage:
		return "single-stage"
	case TierObstacleRouting:
		return "obstacle-routing"
	case TierCompoundReduction:
		return "compound-reduction"
	case TierBranchedOutputs:
		return "branched-multi-output"
	case TierTightIndustrial:
		return "tight-industrial"
	case TierLabyrinthCorridor:
		return "labyrinth-corridor"
	case TierForceBalanced:
		return "force-balanced-compound"
	case TierFrontierIndustrial:
		return "frontier-industrial-4out"
	default:
		return "unknown"
	}
}

// ChassisSpec defines the 2.5D gearbox enclosure in millimeters.
type ChassisSpec struct {
	Width          float64 `json:"width_mm"`
	Height         float64 `json:"height_mm"`
	NumLayers      int     `json:"num_layers"`
	LayerThickness float64 `json:"layer_thickness_mm"`
	WallClearance  float64 `json:"wall_clearance_mm"`
}

// Obstacle defines an axis-aligned rectangular keep-out zone.
// If Layers is empty, the obstacle blocks all layers.
type Obstacle struct {
	ID     string  `json:"id"`
	X      float64 `json:"x_mm"`
	Y      float64 `json:"y_mm"`
	Width  float64 `json:"width_mm"`
	Height float64 `json:"height_mm"`
	Layers []int   `json:"layers,omitempty"`
}

// BlocksLayer reports whether the obstacle occupies the given layer.
func (o Obstacle) BlocksLayer(layer int) bool {
	if len(o.Layers) == 0 {
		return true
	}
	for _, l := range o.Layers {
		if l == layer {
			return true
		}
	}
	return false
}

// InputPortSpec defines the fixed input drive shaft.
type InputPortSpec struct {
	ShaftID   string    `json:"shaft_id"`
	X         float64   `json:"x_mm"`
	Y         float64   `json:"y_mm"`
	Radius    float64   `json:"shaft_radius_mm"`
	PortLayer int       `json:"port_layer"`
	RPM       float64   `json:"rpm"`
	Direction Direction `json:"direction"`
	MaxTorque float64   `json:"max_torque_nm"`
}

// SignedRPM returns the signed angular speed (+CCW, -CW).
func (in InputPortSpec) SignedRPM() float64 {
	return in.RPM * in.Direction.Sign()
}

// OutputPortSpec defines a required fixed output shaft and its kinematic/torque target.
type OutputPortSpec struct {
	ShaftID         string    `json:"shaft_id"`
	X               float64   `json:"x_mm"`
	Y               float64   `json:"y_mm"`
	Radius          float64   `json:"shaft_radius_mm"`
	PortLayer       int       `json:"port_layer"`
	TargetRPM       float64   `json:"target_rpm"`
	Direction       Direction `json:"direction"`
	RPMTolerancePct float64   `json:"rpm_tolerance_pct"`
	RequiredTorque  float64   `json:"required_torque_nm"`
}

// SignedTargetRPM returns the signed target angular speed (+CCW, -CW).
func (out OutputPortSpec) SignedTargetRPM() float64 {
	return out.TargetRPM * out.Direction.Sign()
}

// MaterialSpec defines gear steel mechanical properties.
type MaterialSpec struct {
	Name                string  `json:"name"`
	DensityGPerMM3      float64 `json:"density_g_per_mm3"`
	AllowableBendingMPa float64 `json:"allowable_bending_mpa"`
	AllowableContactMPa float64 `json:"allowable_contact_mpa,omitempty"`
	ElasticCoeffCp      float64 `json:"elastic_coeff_cp,omitempty"`
}

// ConstraintsSpec defines exact manufacturing, geometric, and mechanical constraints.
type ConstraintsSpec struct {
	AllowedModules         []float64 `json:"allowed_modules_mm"`
	MinTeeth               int       `json:"min_teeth"`
	MaxTeeth               int       `json:"max_teeth"`
	MinFaceWidth           float64   `json:"min_face_width_mm"`
	MaxFaceWidth           float64   `json:"max_face_width_mm"`
	MinShaftRadius         float64   `json:"min_shaft_radius_mm"`
	MaxShaftRadius         float64   `json:"max_shaft_radius_mm"`
	MinHubWall             float64   `json:"min_hub_wall_mm"`
	MeshTolerance          float64   `json:"mesh_tolerance_mm"`
	MinClearance           float64   `json:"min_clearance_mm"`
	MeshEfficiency         float64   `json:"mesh_efficiency"`
	MinSafetyFactor        float64   `json:"min_safety_factor"`
	MinContactSafetyFactor float64   `json:"min_contact_safety_factor,omitempty"`
	MaxBearingLoadN        float64   `json:"max_bearing_load_n,omitempty"`
	MaxMassGrams           float64   `json:"max_mass_grams,omitempty"`
	MaxGears               int       `json:"max_gears,omitempty"`
}

// ReferenceBaseline records metrics of the procedurally verified reference solution.
type ReferenceBaseline struct {
	TotalMassGrams  float64 `json:"total_mass_grams"`
	GearCount       int     `json:"gear_count"`
	ShaftCount      int     `json:"shaft_count"`
	MinSafetyFactor float64 `json:"min_safety_factor"`
	InputTorqueNM   float64 `json:"input_torque_nm"`
}

// TaskSpec is a complete self-contained GearBench benchmark problem.
type TaskSpec struct {
	ID          string            `json:"id"`
	Version     string            `json:"version"`
	Seed        int64             `json:"seed"`
	Tier        Tier              `json:"tier"`
	TierName    string            `json:"tier_name"`
	Description string            `json:"description"`
	Chassis     ChassisSpec       `json:"chassis"`
	Obstacles   []Obstacle        `json:"obstacles"`
	Input       InputPortSpec     `json:"input"`
	Outputs     []OutputPortSpec  `json:"outputs"`
	Material    MaterialSpec      `json:"material"`
	Constraints ConstraintsSpec   `json:"constraints"`
	Baseline    ReferenceBaseline `json:"reference_baseline"`
}

// TaskBundle pairs a TaskSpec with its verified reference solution (for dataset verification/testing).
type TaskBundle struct {
	Spec            TaskSpec `json:"spec"`
	ReferenceDesign Design   `json:"reference_design"`
}

// Shaft represents a cylindrical shaft axis spanning its mounted gears and port layer.
type Shaft struct {
	ID     string  `json:"id"`
	X      float64 `json:"x_mm"`
	Y      float64 `json:"y_mm"`
	Radius float64 `json:"radius_mm"`
}

// Gear represents an ISO 53 20-degree involute external spur gear rigidly keyed to a shaft.
type Gear struct {
	ID        string  `json:"id"`
	ShaftID   string  `json:"shaft_id"`
	Layer     int     `json:"layer"`
	Module    float64 `json:"module_mm"`
	Teeth     int     `json:"teeth"`
	FaceWidth float64 `json:"face_width_mm"`
}

// PitchRadius returns the involute pitch circle radius r_p = m*z/2 (mm).
func (g Gear) PitchRadius() float64 {
	return g.Module * float64(g.Teeth) / 2.0
}

// TipRadius returns the outside/addendum circle radius r_a = m*(z+2)/2 (mm).
func (g Gear) TipRadius() float64 {
	return g.Module * (float64(g.Teeth) + 2.0) / 2.0
}

// RootRadius returns the dedendum/root circle radius r_f = m*(z-2.5)/2 (mm).
func (g Gear) RootRadius() float64 {
	return g.Module * (float64(g.Teeth) - 2.5) / 2.0
}

// Design is a candidate gearbox design submitted by an LLM, agent, or solver.
type Design struct {
	Shafts []Shaft `json:"shafts"`
	Gears  []Gear  `json:"gears"`
}

// Severity indicates whether a diagnostic blocks feasibility.
type Severity string

const (
	SeverityError   Severity = "ERROR"
	SeverityWarning Severity = "WARNING"
)

// DiagCategory groups diagnostics into failure taxonomy buckets.
type DiagCategory string

const (
	CatSchema     DiagCategory = "SCHEMA"
	CatGeometry   DiagCategory = "GEOMETRY"
	CatKinematics DiagCategory = "KINEMATICS"
	CatStress     DiagCategory = "STRESS"
	CatBudget     DiagCategory = "BUDGET"
)

// Diagnostic describes a specific physical, geometric, kinematic, or schema finding.
type Diagnostic struct {
	Code     string       `json:"code"`
	Category DiagCategory `json:"category"`
	Severity Severity     `json:"severity"`
	Entities []string     `json:"entities,omitempty"`
	Layer    *int         `json:"layer,omitempty"`
	Message  string       `json:"message"`
	Measured float64      `json:"measured,omitempty"`
	Limit    float64      `json:"limit,omitempty"`
}

// MeshEdge represents two physically meshing gears on the same layer.
type MeshEdge struct {
	GearA               string  `json:"gear_a"`
	GearB               string  `json:"gear_b"`
	ShaftA              string  `json:"shaft_a"`
	ShaftB              string  `json:"shaft_b"`
	Layer               int     `json:"layer"`
	Module              float64 `json:"module_mm"`
	CenterDistance      float64 `json:"center_distance_mm"`
	IdealDistance       float64 `json:"ideal_distance_mm"`
	DistanceError       float64 `json:"distance_error_mm"`
	PowerWatts          float64 `json:"power_watts"`
	TangentialN         float64 `json:"tangential_force_n"`
	PitchVelocity       float64 `json:"pitch_velocity_mps"`
	DynamicFactor       float64 `json:"dynamic_factor_kv"`
	ContactStressMPa    float64 `json:"contact_stress_mpa,omitempty"`
	ContactSafetyFactor float64 `json:"contact_safety_factor,omitempty"`
}

// ShaftResult summarizes simulated kinematics and axial span for a shaft.
type ShaftResult struct {
	ID           string    `json:"id"`
	MinLayer     int       `json:"min_layer"`
	MaxLayer     int       `json:"max_layer"`
	Connected    bool      `json:"connected"`
	SignedRPM    float64   `json:"signed_rpm"`
	AbsRPM       float64   `json:"abs_rpm"`
	Direction    Direction `json:"direction,omitempty"`
	BFSDepth     int       `json:"bfs_depth"`
	BearingLoadN float64   `json:"bearing_load_n,omitempty"`
}

// GearStressResult summarizes computed Lewis bending stress for a gear.
type GearStressResult struct {
	GearID          string  `json:"gear_id"`
	ShaftID         string  `json:"shaft_id"`
	MaxStressMPa    float64 `json:"max_stress_mpa"`
	SafetyFactor    float64 `json:"safety_factor"`
	LewisFormFactor float64 `json:"lewis_form_factor"`
	MassGrams       float64 `json:"mass_grams"`
}

// OutputReport summarizes performance against a single output port specification.
type OutputReport struct {
	ShaftID         string    `json:"shaft_id"`
	Connected       bool      `json:"connected"`
	TargetRPM       float64   `json:"target_rpm"`
	ActualRPM       float64   `json:"actual_rpm"`
	RPMErrorPct     float64   `json:"rpm_error_pct"`
	TargetDirection Direction `json:"target_direction"`
	ActualDirection Direction `json:"actual_direction,omitempty"`
	DirectionMatch  bool      `json:"direction_match"`
	WithinTolerance bool      `json:"within_tolerance"`
	RequiredTorque  float64   `json:"required_torque_nm"`
	PowerWatts      float64   `json:"power_watts"`
}

// ScoreBreakdown details the granular 0-100 benchmark score.
type ScoreBreakdown struct {
	GeometryScore    float64 `json:"geometry_score"`    // 0..25
	KinematicsScore  float64 `json:"kinematics_score"`  // 0..25
	StressScore      float64 `json:"stress_score"`      // 0..20
	FeasibilityBonus float64 `json:"feasibility_bonus"` // 0 or 15
	EfficiencyScore  float64 `json:"efficiency_score"`  // 0..15 (only if feasible)
	TotalScore       float64 `json:"total_score"`       // 0..100
}

// EvalResult is the complete deterministic verification report for a Design against a TaskSpec.
type EvalResult struct {
	TaskID               string             `json:"task_id"`
	Feasible             bool               `json:"feasible"`
	Score                ScoreBreakdown     `json:"score"`
	ErrorCount           int                `json:"error_count"`
	WarningCount         int                `json:"warning_count"`
	Diagnostics          []Diagnostic       `json:"diagnostics"`
	Meshes               []MeshEdge         `json:"meshes"`
	Shafts               []ShaftResult      `json:"shafts"`
	GearStresses         []GearStressResult `json:"gear_stresses"`
	Outputs              []OutputReport     `json:"outputs"`
	TotalMassGrams       float64            `json:"total_mass_grams"`
	MassRatioVsRef       float64            `json:"mass_ratio_vs_ref"`
	RequiredInputTorque    float64            `json:"required_input_torque_nm"`
	RequiredInputPowerW    float64            `json:"required_input_power_w"`
	MinSafetyFactor        float64            `json:"min_safety_factor"`
	MinContactSafetyFactor float64            `json:"min_contact_safety_factor,omitempty"`
	MaxBearingLoadN        float64            `json:"max_bearing_load_n,omitempty"`
	HasKinematicLock       bool               `json:"has_kinematic_lock"`
	FailureCategoryCount   map[string]int     `json:"failure_category_count"`
}

// DefaultSteel returns standard AISI 4140 alloy gear steel properties.
func DefaultSteel() MaterialSpec {
	return MaterialSpec{
		Name:                "AISI-4140-Alloy-Steel",
		DensityGPerMM3:      7.85e-3, // 7850 kg/m^3
		AllowableBendingMPa: 250.0,
		AllowableContactMPa: 950.0,
		ElasticCoeffCp:      191.0,
	}
}

// DefaultConstraints returns canonical manufacturing & physical constraints.
func DefaultConstraints() ConstraintsSpec {
	return ConstraintsSpec{
		AllowedModules:  []float64{1.0, 1.5, 2.0, 2.5, 3.0},
		MinTeeth:        12,
		MaxTeeth:        120,
		MinFaceWidth:    4.0,
		MaxFaceWidth:    15.0,
		MinShaftRadius:  3.0,
		MaxShaftRadius:  12.0,
		MinHubWall:      2.0,
		MeshTolerance:   0.05,
		MinClearance:    1.0,
		MeshEfficiency:  0.98,
		MinSafetyFactor: 1.5,
	}
}

// IsFinite reports whether v is neither NaN nor Inf.
func IsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
