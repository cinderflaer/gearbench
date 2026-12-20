# GearBench Formal Mathematical Specification (v1.1.0)

This document defines the exact physical, geometric, kinematic, and structural rules enforced deterministically by `internal/physics.Evaluate`.

---

## 1. Units & Coordinate Frame

- Coordinates `(x_mm, y_mm)` lie in a 2D Cartesian frame with origin `(0, 0)` at bottom-left of `[0, width_mm] × [0, height_mm]`.
- Axial layers are discrete integers $L \in \{0, 1, \dots, N_{\text{layers}}-1\}$, each of thickness $t_L$ (`layer_thickness_mm`).
- Angular velocity $\omega$ is measured in `RPM`, signed by right-hand rule viewed from $+Z$: **CCW** is $+|\omega|$, **CW** is $-|\omega|$.
- Torque is in `N·m`, tangential force in `N`, bending stress in `MPa` ($\text{N/mm}^2$), mass in grams (`g`).

---

## 2. Involute Spur Gear Geometry (ISO 53, 20° Pressure Angle)

For a gear with module $m \in \text{allowed\_modules\_mm}$ and integer teeth $z \in [\text{min\_teeth}, \text{max\_teeth}]$:

$$r_p = \frac{m z}{2}, \qquad r_a = \frac{m(z + 2)}{2}, \qquad r_f = \frac{m(z - 2.5)}{2}$$

- **Hub wall integrity:** $r_f \ge r_{\text{shaft}} + w_{\text{hub}}$ (`INSUFFICIENT_HUB_WALL`).
- **Face width:** $b_{\min} \le b \le \min(b_{\max}, t_L)$ (`FACE_WIDTH_OUT_OF_RANGE`).

---

## 3. Purely Geometric Meshing & 2.5D Clearances

No adjacency graph is accepted from the model. For every shaft $S$, its physical axial span is the closed interval:

$$[L_{\min}(S), L_{\max}(S)] = \left[\min(\{L_{\text{port}}(S)\} \cup \{g.L : g \in S\}),\; \max(\{L_{\text{port}}(S)\} \cup \{g.L : g \in S\})\right]$$

1. **Same-layer gear pairs $(g_1, g_2)$:**
   - Same shaft $\implies$ `SAME_SHAFT_LAYER_COLLISION`.
   - Let $d = \sqrt{(x_1 - x_2)^2 + (y_1 - y_2)^2}$ and $C = r_{p,1} + r_{p,2}$.
   - **Valid mesh** iff $|m_1 - m_2| \le 10^{-6}$ and $|d - C| \le \varepsilon_{\text{mesh}}$ (default `0.05 mm`).
   - Otherwise, if $d < r_{a,1} + r_{a,2} + c_{\min}$ (default `1.0 mm`):
     - `MODULE_MISMATCH_COLLISION` if $m_1 \ne m_2$
     - `MESH_TOLERANCE_VIOLATION` if $m_1 = m_2$ and $|d - C| \le 2.5\,m_1$
     - `GEAR_CLEARANCE_COLLISION` otherwise.
2. **Shaft-to-shaft clearance:** Distinct shafts with overlapping axial spans must satisfy $d(S_1, S_2) \ge r_{S_1} + r_{S_2} + c_{\min}$ (`SHAFT_SHAFT_COLLISION`).
3. **Passing-shaft interference:** For any gear $g$ on layer $L$ and any other shaft $S' \ne g.\text{shaft}$ with $L_{\min}(S') \le L \le L_{\max}(S')$:
   $$d(g.\text{shaft}, S') \ge r_a(g) + r_{S'} + c_{\min} \quad (\text{GEAR\_PASSING\_SHAFT\_COLLISION})$$
4. **Chassis wall clearance:** Every gear tip circle and shaft cylinder must stay inside $[w_c, W - w_c] \times [w_c, H - w_c]$.
5. **Keep-out obstacles:** For each axis-aligned rectangle $O$ active on layer $L$, exact point-to-AABB Euclidean distance $d_{\text{rect}}(c, O)$ must satisfy $d_{\text{rect}} \ge r + c_{\min}$ for all gears (tip radius) and spanning shafts (shaft radius) on layer $L$.

---

## 4. Kinematics & Jamming Detection

Each geometric mesh $(g_A \text{ on } S_A, g_B \text{ on } S_B)$ imposes:

$$\omega_{S_B} = -\frac{z_A}{z_B} \omega_{S_A}$$

Breadth-first propagation starts at the input shaft with $\omega_{\text{in}} = \pm \text{RPM}_{\text{in}}$.
- Any already-visited shaft reached via an alternate edge whose implied $\omega'$ differs from $\omega$ by more than $10^{-5}\max(1, |\omega|)$ triggers **`KINEMATIC_LOCK`** (hard failure).
- Any shaft unreachable from `input` triggers **`DISCONNECTED_SHAFT`**.
- Every required output shaft must be connected, match exact spin direction (`OUTPUT_WRONG_DIRECTION`), and satisfy:
  $$\frac{\big||\omega_{\text{out}}| - \text{RPM}_{\text{target}}\big|}{\text{RPM}_{\text{target}}} \times 100 \le \text{rpm\_tolerance\_pct}$$

---

## 5. Power Flow, Lewis Bending Stress & Steel Mass

On a non-locked driven drivetrain:

1. Output $k$ demands mechanical power $P_{\text{out},k} = T_{\text{req},k} \cdot \frac{2\pi |\omega_k|}{60}$ (`W`).
2. Traversing shafts in reverse BFS order, each mesh edge draws $P_{\text{drawn}} = P_{\text{delivered}} / \eta$ (default $\eta = 0.98$) from its upstream parent shaft.
3. Input shaft torque $T_{\text{in,req}} = P_{\text{in}} / (2\pi |\omega_{\text{in}}| / 60)$ must not exceed `max_torque_nm` (`INPUT_TORQUE_EXCEEDED`).
4. For each loaded mesh $(g_u \to g_v)$:
   - Driving torque: $T_u = P_{\text{drawn}} / \omega_u$ (`N·m`)
   - Tangential force: $F_t = \frac{1000\,T_u}{r_{p,u}}$ (`N`)
   - Pitch-line velocity: $v = \frac{\pi (2 r_{p,u}) |\text{RPM}_u|}{60000}$ (`m/s`)
   - AGMA cut-gear velocity factor: $K_v = \frac{6.1 + v}{6.1}$
   - Engaged face width: $b_{\text{eff}} = \min(b_u, b_v)$ (`mm`)
   - Lewis bending stress on each mating gear:
     $$\sigma_i = K_v \frac{F_t}{b_{\text{eff}} \cdot m \cdot Y(z_i)} \quad (\text{MPa})$$
     where $Y(z)$ is linearly interpolated from Shigley's 20° full-depth Lewis form factor table ($Y(12)=0.245, Y(20)=0.322, Y(40)\approx 0.389, Y(100)=0.447$).
   - Safety factor: $SF_i = \sigma_{\text{allow}} / \max(\sigma_i) \ge SF_{\min}$ (default AISI 4140 steel: $\sigma_{\text{allow}} = 250\text{ MPa}, SF_{\min} = 1.5$).
5. **Hertzian Contact / Pitting Stress (v1.1 opt-in, active when `min_contact_safety_factor > 0`):**
   On each loaded mesh $(g_u \to g_v)$ with smaller pitch diameter $d_{p,\min} = 2\min(r_{p,u}, r_{p,v})$ (`mm`), gear ratio $u = \max(z_u, z_v)/\min(z_u, z_v) \ge 1$, and elastic coefficient $C_p = 191.0\;\text{MPa}^{1/2}$ (steel-on-steel):
   $$\sigma_H = C_p \sqrt{\frac{K_v F_t}{b_{\text{eff}}\, d_{p,\min}} \cdot \frac{u + 1}{u}} \quad (\text{MPa}), \qquad SF_H = \frac{\sigma_{H,\text{allow}}}{\sigma_H} \ge SF_{H,\min}$$
   Default case-hardened AISI 4140 steel: $\sigma_{H,\text{allow}} = 950\text{ MPa}$. Violations emit `CONTACT_STRESS_FAILURE` (`CatStress`).
6. **2D Vector Bearing Radial Load (v1.1 opt-in, active when `max_bearing_load_n > 0`):**
   On each loaded mesh $(u \to v)$ with unit centerline vector $\hat{e}_{uv} = (x_v - x_u, y_v - y_u)/d$, 20° separating radial force $F_r = F_t \tan 20^\circ$, and driver spin sign $s = \operatorname{sgn}(\omega_u) \in \{+1, -1\}$, the tangent vector is $\hat{t}_{uv} = (-s\,\hat{e}_{uv,y},\; s\,\hat{e}_{uv,x})$. The 2D action force on driven shaft $v$ is $\vec{F}_{u\to v} = F_r \hat{e}_{uv} + F_t \hat{t}_{uv}$, and the reaction on driver shaft $u$ is $-\vec{F}_{u\to v}$. Summing vector forces over all meshes touching shaft $S$ gives resultant radial bearing load:
   $$F_{\text{bearing}}(S) = \sqrt{\left(\sum F_x\right)^2 + \left(\sum F_y\right)^2} \le F_{\text{bearing,max}}$$
   Violations emit `BEARING_LOAD_EXCEEDED` (`CatStress`). Balanced multi-branch splitters cancel opposing forces vectorially.
7. **Steel Mass** ($\rho = 7.85 \times 10^{-3}\text{ g/mm}^3$):
   $$M = \rho \left[ \sum_{g} \pi (r_{p,g}^2 - r_{\text{shaft}(g)}^2)\, b_g + \sum_{S} \pi r_S^2 \,(L_{\max}(S) - L_{\min}(S) + 1)\, t_L \right]$$

---

## 6. Frontier Hard Tiers (Tiers 6–8, v1.1)

Tiers 6–8 (`gearbench suite --hard`, `gearbench harbor --hard`) preserve Tiers 1–5 completely unchanged while adding dense obstacle packing (`10–16` keep-out blocks leaving ~3–6 mm corridors), `0.02 mm` mesh tolerance, `0.05–0.1%` RPM tolerance, Hertzian pitting limits, 2D vector bearing load caps, and tight mass/gear budgets (`1.08×–1.15×` reference mass):

- **Tier 6 (`labyrinth-corridor`):** 3 layers (`380×260 mm`), 1 output via 5-stage serpentine 2.5D path (6 shafts, 8 gears), 10–14 dense obstacles, `MinContactSafetyFactor = 1.25`.
- **Tier 7 (`force-balanced-compound`):** 4 layers (`420×300 mm`), 3 outputs across layers 1–3, 8–12 dense obstacles, `0.05%` RPM tol, `MinContactSafetyFactor = 1.30`, `MaxBearingLoadN = 1.20× ref`.
- **Tier 8 (`frontier-industrial-4out`):** 5 layers (`460×340 mm`), 4 outputs across layers 1–4, 12–16 dense obstacles, `0.05%` RPM tol, `MinContactSafetyFactor = 1.30`, `MaxBearingLoadN = 1.15× ref`, `MaxMassGrams = 1.08× ref`.

---

## 7. Anti-Contamination Protocol

- Public development suites (`gearbench suite --base-seed 2026`) omit `refs/` by default so only `TaskSpec` JSON files are distributed.
- Private evaluation leaderboards generate disjoint seed ranges (`--base-seed 900000`) at evaluation time.
- Verification is 100% open-ended: any valid design meeting physical constraints passes regardless of topology or distance from the reference synthesizer.
