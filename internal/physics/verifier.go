package physics

import (
	"math"

	"github.com/cinderflaer/gearbench/internal/schema"
)

// Evaluate deterministically verifies a candidate gearbox Design against a TaskSpec.
// It infers all gear meshes purely from 2.5D coordinates and checks geometric clearances,
// kinematic consistency, output RPM/direction targets, torque budget, and Lewis bending stress.
func Evaluate(spec schema.TaskSpec, design schema.Design) schema.EvalResult {
	ga := analyzeGeometry(spec, design)
	ka := analyzeKinematics(spec, ga)
	sa := analyzeStressAndMass(spec, ga, ka)

	allDiags := make([]schema.Diagnostic, 0, len(ga.diagnostics)+len(ka.diagnostics)+len(sa.diagnostics))
	allDiags = append(allDiags, ga.diagnostics...)
	allDiags = append(allDiags, ka.diagnostics...)
	allDiags = append(allDiags, sa.diagnostics...)

	errCount := 0
	warnCount := 0
	catCounts := make(map[string]int)
	for _, d := range allDiags {
		if d.Severity == schema.SeverityError {
			errCount++
			catCounts[string(d.Category)]++
		} else {
			warnCount++
		}
	}

	feasible := errCount == 0 && len(design.Gears) > 0 && len(design.Shafts) > 0

	// Deterministic ordered shaft results slice.
	shaftResults := make([]schema.ShaftResult, 0, len(ga.sortedShaftIDs))
	for _, sid := range ga.sortedShaftIDs {
		shaftResults = append(shaftResults, *ka.shaftResults[sid])
	}

	score := computeScore(spec, ga, ka, sa, feasible)

	massRatio := 0.0
	if spec.Baseline.TotalMassGrams > 0 && sa.totalMassGrams > 0 {
		massRatio = sa.totalMassGrams / spec.Baseline.TotalMassGrams
	}

	return schema.EvalResult{
		TaskID:               spec.ID,
		Feasible:             feasible,
		Score:                score,
		ErrorCount:           errCount,
		WarningCount:         warnCount,
		Diagnostics:          allDiags,
		Meshes:               ga.meshes,
		Shafts:               shaftResults,
		GearStresses:         sa.gearStresses,
		Outputs:              ka.outputReports,
		TotalMassGrams:       sa.totalMassGrams,
		MassRatioVsRef:       massRatio,
		RequiredInputTorque:    sa.requiredInputTorque,
		RequiredInputPowerW:    sa.requiredInputPowerW,
		MinSafetyFactor:        sa.minSafetyFactor,
		MinContactSafetyFactor: sa.minContactSafetyFactor,
		MaxBearingLoadN:        sa.maxBearingLoadN,
		HasKinematicLock:       ka.hasLock,
		FailureCategoryCount:   catCounts,
	}
}

//syubil:requires nonnil(ga) && nonnil(ka) && nonnil(sa)
func computeScore(spec schema.TaskSpec, ga *geometryAnalysis, ka *kinematicsAnalysis, sa *stressAnalysis, feasible bool) schema.ScoreBreakdown {
	var sb schema.ScoreBreakdown
	if ga == nil || ka == nil || sa == nil {
		return sb
	}

	// 1. Geometry score (0..25): fraction of gears and shafts free of geometric/schema violations.
	totalEntities := len(ga.sortedGearIDs) + len(ga.sortedShaftIDs)
	if totalEntities > 0 && !ga.schemaFatal {
		badCount := 0
		for _, gid := range ga.sortedGearIDs {
			if ga.violatingGears[gid] {
				badCount++
			}
		}
		for _, sid := range ga.sortedShaftIDs {
			if ga.violatingShafts[sid] {
				badCount++
			}
		}
		cleanEntities := totalEntities - badCount
		if cleanEntities < 0 {
			cleanEntities = 0
		}
		sb.GeometryScore = 25.0 * float64(cleanEntities) / float64(totalEntities)
		// Penalize missing port shafts.
		for _, d := range ga.diagnostics {
			if d.Code == "MISSING_PORT_SHAFT" {
				sb.GeometryScore *= 0.5
			}
		}
	}

	// 2. Kinematics score (0..25): zero locks, output connectivity, direction, and continuous RPM closeness.
	if len(ka.outputReports) > 0 && !ka.hasLock {
		perOut := 25.0 / float64(len(ka.outputReports))
		for _, out := range ka.outputReports {
			if !out.Connected {
				continue
			}
			// 30% for connectivity, 20% for spin direction, 50% for smooth RPM accuracy.
			outPts := 0.30
			if out.DirectionMatch {
				outPts += 0.20
			}
			// Smooth decay: 1.0 inside tolerance, decays smoothly toward 0 at 100% RPM error.
			if out.WithinTolerance {
				outPts += 0.50
			} else {
				closeness := math.Exp(-out.RPMErrorPct / 20.0)
				outPts += 0.50 * closeness
			}
			sb.KinematicsScore += perOut * outPts
		}
		// Penalize disconnected stray shafts.
		disconnected := 0
		for _, sr := range ka.shaftResults {
			if !sr.Connected {
				disconnected++
			}
		}
		if disconnected > 0 && len(ka.shaftResults) > 0 {
			frac := float64(len(ka.shaftResults)-disconnected) / float64(len(ka.shaftResults))
			sb.KinematicsScore *= frac
		}
	}

	// 3. Stress & torque score (0..20).
	if !ka.hasLock && sa.stressedGearsTotal > 0 {
		stressFrac := float64(sa.stressedGearsSafe) / float64(sa.stressedGearsTotal)
		torqueOK := 1.0
		reqTorque := sa.requiredInputTorque
		if spec.Input.MaxTorque > 0 && reqTorque > spec.Input.MaxTorque && reqTorque > 0 {
			torqueOK = math.Max(0.0, spec.Input.MaxTorque/reqTorque)
		}
		sb.StressScore = 20.0 * (0.75*stressFrac + 0.25*torqueOK)
	}

	// 4. Hard feasibility gate (+15) and mass efficiency bonus (0..15).
	if feasible {
		sb.FeasibilityBonus = 15.0
		if spec.Baseline.TotalMassGrams > 0 && sa.totalMassGrams > 0 {
			eff := spec.Baseline.TotalMassGrams / sa.totalMassGrams
			if eff > 1.25 {
				eff = 1.25
			}
			sb.EfficiencyScore = 15.0 * (eff / 1.25)
		} else {
			sb.EfficiencyScore = 12.0
		}
	}

	sb.TotalScore = round2(sb.GeometryScore + sb.KinematicsScore + sb.StressScore + sb.FeasibilityBonus + sb.EfficiencyScore)
	sb.GeometryScore = round2(sb.GeometryScore)
	sb.KinematicsScore = round2(sb.KinematicsScore)
	sb.StressScore = round2(sb.StressScore)
	sb.EfficiencyScore = round2(sb.EfficiencyScore)
	return sb
}

func round2(v float64) float64 {
	return math.Round(v*100.0) / 100.0
}
