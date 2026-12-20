package physics

import (
	"fmt"
	"math"

	"github.com/cinderflaer/gearbench/internal/schema"
)

// Standard Shigley Lewis form factor Y(z) for 20-degree full-depth involute spur gears.
var lewisTable = [][2]float64{
	{12, 0.245},
	{13, 0.261},
	{14, 0.277},
	{15, 0.290},
	{16, 0.296},
	{17, 0.303},
	{18, 0.309},
	{19, 0.314},
	{20, 0.322},
	{21, 0.328},
	{22, 0.331},
	{24, 0.337},
	{26, 0.346},
	{28, 0.353},
	{30, 0.359},
	{34, 0.371},
	{38, 0.384},
	{43, 0.397},
	{50, 0.409},
	{60, 0.422},
	{75, 0.435},
	{100, 0.447},
	{150, 0.460},
	{300, 0.472},
	{400, 0.480},
}

// LewisFormFactor returns the 20-degree full-depth Lewis form factor Y(z)
// by linear interpolation of the standard Shigley engineering table.
func LewisFormFactor(teeth int) float64 {
	if teeth <= 0 {
		return 0.0
	}
	z := float64(teeth)
	if z <= lewisTable[0][0] {
		// Extrapolate conservatively below 12 teeth (undercut zone).
		return math.Max(0.10, lewisTable[0][1]-0.015*(lewisTable[0][0]-z))
	}
	last := lewisTable[len(lewisTable)-1]
	if z >= last[0] {
		return last[1]
	}
	for i := 0; i < len(lewisTable)-1; i++ {
		z0, y0 := lewisTable[i][0], lewisTable[i][1]
		z1, y1 := lewisTable[i+1][0], lewisTable[i+1][1]
		span := z1 - z0
		if z >= z0 && z <= z1 && span > 0 {
			t := (z - z0) / span
			return y0 + t*(y1-y0)
		}
	}
	return last[1]
}

// DynamicFactorAGMA computes the commercial cut-gear AGMA velocity factor Kv = (6.1 + v) / 6.1,
// where v is pitch-line velocity in m/s.
func DynamicFactorAGMA(pitchVelocityMPS float64) float64 {
	if pitchVelocityMPS < 0 {
		pitchVelocityMPS = -pitchVelocityMPS
	}
	return (6.1 + pitchVelocityMPS) / 6.1
}

type stressAnalysis struct {
	gearStresses           []schema.GearStressResult
	diagnostics            []schema.Diagnostic
	totalMassGrams         float64
	requiredInputTorque    float64
	requiredInputPowerW    float64
	minSafetyFactor        float64
	minContactSafetyFactor float64
	maxBearingLoadN        float64
	stressedGearsTotal     int
	stressedGearsSafe      int
}

//syubil:requires nonnil(ga) && nonnil(ka)
func analyzeStressAndMass(spec schema.TaskSpec, ga *geometryAnalysis, ka *kinematicsAnalysis) *stressAnalysis {
	sa := &stressAnalysis{
		minSafetyFactor:        math.Inf(1),
		minContactSafetyFactor: math.Inf(1),
	}
	if ga == nil || ka == nil {
		return sa
	}

	defSteel := schema.DefaultSteel()
	rho := spec.Material.DensityGPerMM3
	if rho <= 0 {
		rho = defSteel.DensityGPerMM3
	}
	allowMPa := spec.Material.AllowableBendingMPa
	if allowMPa <= 0 {
		allowMPa = defSteel.AllowableBendingMPa
	}
	allowContactMPa := spec.Material.AllowableContactMPa
	if allowContactMPa <= 0 {
		allowContactMPa = defSteel.AllowableContactMPa
	}
	cp := spec.Material.ElasticCoeffCp
	if cp <= 0 {
		cp = defSteel.ElasticCoeffCp
	}
	eta := spec.Constraints.MeshEfficiency
	if eta <= 0 || eta > 1.0 {
		eta = 0.98
	}
	tan20 := math.Tan(20.0 * math.Pi / 180.0)

	// 1. Compute physical steel mass (gears + shafts) unconditionally for valid geometries.
	gearMass := make(map[string]float64, len(ga.sortedGearIDs))
	for _, gid := range ga.sortedGearIDs {
		g := ga.gearsByID[gid]
		sm := ga.shaftsByID[g.ShaftID]
		rp := g.PitchRadius()
		rs := sm.shaft.Radius
		area := math.Pi * (rp*rp - rs*rs)
		if area < 0 {
			area = 0
		}
		m := area * g.FaceWidth * rho
		gearMass[gid] = m
		sa.totalMassGrams += m
	}
	for _, sid := range ga.sortedShaftIDs {
		sm := ga.shaftsByID[sid]
		layers := sm.maxLayer - sm.minLayer + 1
		if layers < 1 {
			layers = 1
		}
		length := float64(layers) * spec.Chassis.LayerThickness
		vol := math.Pi * sm.shaft.Radius * sm.shaft.Radius * length
		sa.totalMassGrams += vol * rho
	}

	if spec.Constraints.MaxMassGrams > 0 && sa.totalMassGrams > spec.Constraints.MaxMassGrams+floatZeroTol {
		sa.diagnostics = append(sa.diagnostics, schema.Diagnostic{
			Code:     "MASS_BUDGET_EXCEEDED",
			Category: schema.CatBudget,
			Severity: schema.SeverityError,
			Message:  fmt.Sprintf("total gearbox mass %.2f g exceeds max_mass_grams %.2f g", sa.totalMassGrams, spec.Constraints.MaxMassGrams),
			Measured: sa.totalMassGrams,
			Limit:    spec.Constraints.MaxMassGrams,
		})
	}

	// 2. Backward power flow from outputs to input along the BFS DAG.
	maxGearStress := make(map[string]float64, len(ga.sortedGearIDs))
	bearingFx := make(map[string]float64, len(ga.sortedShaftIDs))
	bearingFy := make(map[string]float64, len(ga.sortedShaftIDs))

	if !ka.hasLock && len(ka.bfsOrder) > 0 {
		powerNeed := make(map[string]float64, len(ka.bfsOrder))
		for _, outRep := range ka.outputReports {
			if outRep.Connected && outRep.PowerWatts > 0 {
				powerNeed[outRep.ShaftID] += outRep.PowerWatts
			}
		}

		// Traverse in reverse BFS order (leaves back to input root).
		for i := len(ka.bfsOrder) - 1; i >= 0; i-- {
			v := ka.bfsOrder[i]
			pNeed := powerNeed[v]
			if v == spec.Input.ShaftID {
				sa.requiredInputPowerW = pNeed
				omegaIn := 2.0 * math.Pi * math.Abs(spec.Input.SignedRPM()) / 60.0
				if omegaIn > 0 {
					sa.requiredInputTorque = pNeed / omegaIn
				}
				continue
			}
			if pNeed <= 0 {
				continue
			}
			parents := ka.upstreamMeshIdxs[v]
			parentCount := float64(len(parents))
			if parentCount > 0 && eta > 0 {
				perBranchDelivered := pNeed / parentCount
				perBranchDrawn := perBranchDelivered / eta

				for _, meshIdx := range parents {
					m := &ga.meshes[meshIdx]
					var uShaft string
					var gDrive, gDriven schema.Gear
					if m.ShaftA == v {
						uShaft = m.ShaftB
						gDrive = ga.gearsByID[m.GearB]
						gDriven = ga.gearsByID[m.GearA]
					} else {
						uShaft = m.ShaftA
						gDrive = ga.gearsByID[m.GearA]
						gDriven = ga.gearsByID[m.GearB]
					}

					powerNeed[uShaft] += perBranchDrawn

					uRes := ka.shaftResults[uShaft]
					if uRes == nil {
						continue
					}
					omegaU := 2.0 * math.Pi * uRes.AbsRPM / 60.0
					rpDrive := gDrive.PitchRadius()
					if omegaU > 0 && rpDrive > 0 {
						torqueDrive := perBranchDrawn / omegaU // N*m
						ft := (torqueDrive * 1000.0) / rpDrive // N
						pitchVel := math.Pi * (2.0 * rpDrive) * uRes.AbsRPM / 60000.0 // m/s
						kv := DynamicFactorAGMA(pitchVel)
						bEff := math.Min(gDrive.FaceWidth, gDriven.FaceWidth)

						m.PowerWatts = perBranchDrawn
						m.TangentialN = ft
						m.PitchVelocity = pitchVel
						m.DynamicFactor = kv

						if bEff > 0 && gDrive.Module > 0 && gDriven.Module > 0 {
							yDrive := LewisFormFactor(gDrive.Teeth)
							yDriven := LewisFormFactor(gDriven.Teeth)
							denomDrive := bEff * gDrive.Module * yDrive
							if denomDrive > 0 {
								sDrive := kv * ft / denomDrive
								if sDrive > maxGearStress[gDrive.ID] {
									maxGearStress[gDrive.ID] = sDrive
								}
							}
							denomDriven := bEff * gDriven.Module * yDriven
							if denomDriven > 0 {
								sDriven := kv * ft / denomDriven
								if sDriven > maxGearStress[gDriven.ID] {
									maxGearStress[gDriven.ID] = sDriven
								}
							}
						}

						// Hertzian contact / pitting stress (Shigley/AGMA 20-deg full-depth steel spur gears).
						rpDriven := gDriven.PitchRadius()
						dpMin := 2.0 * math.Min(rpDrive, rpDriven)
						zMin := float64(min(gDrive.Teeth, gDriven.Teeth))
						zMax := float64(max(gDrive.Teeth, gDriven.Teeth))
						if bEff > 0 && dpMin > 0 && zMin > 0 && zMax >= zMin && ft > 0 && kv > 0 && cp > 0 {
							uRatio := zMax / zMin
							denomH := bEff * dpMin
							if uRatio > 0 && denomH > 0 {
								radicand := (kv * ft / denomH) * ((uRatio + 1.0) / uRatio)
								if radicand > 0 {
									sigmaH := cp * math.Sqrt(radicand)
									if sigmaH > 0 {
										m.ContactStressMPa = sigmaH
										csf := allowContactMPa / sigmaH
										m.ContactSafetyFactor = csf
										if csf < sa.minContactSafetyFactor {
											sa.minContactSafetyFactor = csf
										}
										if spec.Constraints.MinContactSafetyFactor > 0 && csf < spec.Constraints.MinContactSafetyFactor-1e-6 {
											sa.diagnostics = append(sa.diagnostics, schema.Diagnostic{
												Code:     "CONTACT_STRESS_FAILURE",
												Category: schema.CatStress,
												Severity: schema.SeverityError,
												Entities: []string{gDrive.ID, gDriven.ID},
												Layer:    intPtr(m.Layer),
												Message:  fmt.Sprintf("mesh %q-%q Hertzian contact stress %.2f MPa gives safety factor %.2f < required %.2f", gDrive.ID, gDriven.ID, sigmaH, csf, spec.Constraints.MinContactSafetyFactor),
												Measured: csf,
												Limit:    spec.Constraints.MinContactSafetyFactor,
											})
										}
									}
								}
							}
						}

						// 2D vector bearing radial load accumulation (action on driven v, reaction on driver u).
						uMeta := ga.shaftsByID[uShaft]
						vMeta := ga.shaftsByID[v]
						if uMeta != nil && vMeta != nil && ft > 0 {
							dx := vMeta.shaft.X - uMeta.shaft.X
							dy := vMeta.shaft.Y - uMeta.shaft.Y
							dist := math.Hypot(dx, dy)
							if dist > 0 {
								ux := dx / dist
								uy := dy / dist
								fr := ft * tan20
								spinSign := 1.0
								if uRes.SignedRPM < 0 {
									spinSign = -1.0
								}
								tux := -spinSign * uy
								tuy := spinSign * ux
								fxOnV := fr*ux + ft*tux
								fyOnV := fr*uy + ft*tuy
								bearingFx[v] += fxOnV
								bearingFy[v] += fyOnV
								bearingFx[uShaft] -= fxOnV
								bearingFy[uShaft] -= fyOnV
							}
						}
					}
				}
			}
		}

		// Record resultant 2D radial bearing loads per shaft and check optional limit.
		for _, sid := range ga.sortedShaftIDs {
			fBear := math.Hypot(bearingFx[sid], bearingFy[sid])
			if sr := ka.shaftResults[sid]; sr != nil {
				sr.BearingLoadN = fBear
			}
			if fBear > sa.maxBearingLoadN {
				sa.maxBearingLoadN = fBear
			}
			if spec.Constraints.MaxBearingLoadN > 0 && fBear > spec.Constraints.MaxBearingLoadN+1e-6 {
				sa.diagnostics = append(sa.diagnostics, schema.Diagnostic{
					Code:     "BEARING_LOAD_EXCEEDED",
					Category: schema.CatStress,
					Severity: schema.SeverityError,
					Entities: []string{sid},
					Message:  fmt.Sprintf("shaft %q radial bearing load %.2f N exceeds max_bearing_load_n %.2f N", sid, fBear, spec.Constraints.MaxBearingLoadN),
					Measured: fBear,
					Limit:    spec.Constraints.MaxBearingLoadN,
				})
			}
		}

		// Check input torque limit.
		if spec.Input.MaxTorque > 0 && sa.requiredInputTorque > spec.Input.MaxTorque+1e-6 {
			sa.diagnostics = append(sa.diagnostics, schema.Diagnostic{
				Code:     "INPUT_TORQUE_EXCEEDED",
				Category: schema.CatStress,
				Severity: schema.SeverityError,
				Entities: []string{spec.Input.ShaftID},
				Message:  fmt.Sprintf("required input torque %.3f N*m exceeds motor max_torque_nm %.3f N*m", sa.requiredInputTorque, spec.Input.MaxTorque),
				Measured: sa.requiredInputTorque,
				Limit:    spec.Input.MaxTorque,
			})
		}
	}

	// 3. Evaluate Lewis bending safety factor for each gear.
	for _, gid := range ga.sortedGearIDs {
		g := ga.gearsByID[gid]
		sigma := maxGearStress[gid]
		sf := math.Inf(1)
		if sigma > 0 {
			sf = allowMPa / sigma
			sa.stressedGearsTotal++
			if sf < sa.minSafetyFactor {
				sa.minSafetyFactor = sf
			}
			if sf >= spec.Constraints.MinSafetyFactor-1e-6 {
				sa.stressedGearsSafe++
			} else {
				sa.diagnostics = append(sa.diagnostics, schema.Diagnostic{
					Code:     "LEWIS_STRESS_FAILURE",
					Category: schema.CatStress,
					Severity: schema.SeverityError,
					Entities: []string{g.ID, g.ShaftID},
					Layer:    intPtr(g.Layer),
					Message:  fmt.Sprintf("gear %q tooth bending stress %.2f MPa gives safety factor %.2f < required %.2f (increase module or face width)", g.ID, sigma, sf, spec.Constraints.MinSafetyFactor),
					Measured: sf,
					Limit:    spec.Constraints.MinSafetyFactor,
				})
			}
		}
		resSF := sf
		if math.IsInf(resSF, 1) {
			resSF = 999.0 // unloaded / zero-stress sentinel for clean JSON marshaling
		}
		sa.gearStresses = append(sa.gearStresses, schema.GearStressResult{
			GearID:          g.ID,
			ShaftID:         g.ShaftID,
			MaxStressMPa:    sigma,
			SafetyFactor:    resSF,
			LewisFormFactor: LewisFormFactor(g.Teeth),
			MassGrams:       gearMass[gid],
		})
	}

	if math.IsInf(sa.minSafetyFactor, 1) {
		sa.minSafetyFactor = 0
	}
	if math.IsInf(sa.minContactSafetyFactor, 1) {
		sa.minContactSafetyFactor = 0
	}

	return sa
}
