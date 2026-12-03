# Assumptions and the code rules modelled

ElevatorSim is a **screening aid for architects, not a compliance certification**. It sizes an elevator system, checks it by simulation and lists the code rules it can check, each with its clause. Clause references and limits are unverified until checked against the code editions the jurisdiction adopted. The authority having jurisdiction and a qualified elevator consultant decide compliance.

This page lists what the numbers rest on. The code rules at the end are generated from the rule files the checklist runs (`compliance/rules/*.json`), and a test keeps the two identical.

## Building and units

- Floors are numbered from 1; floor 1 is the main lobby and the fire service access level. Every floor has the same height.
- The population is everyone above the lobby, spread evenly over the floors a group serves.
- The engine works in SI units. Imperial units (ft, lb, fpm) only change what is displayed and exported.
- Code family: ASME A17.1 / IBC by default, or EN 81 / ISO 8100, chosen per project. Each family is one rules file, header and rules, so another code can be added as data with no program change (`docs/ADDING-A-CODE.md`).

## Traffic

- **Sizing traffic is the morning up-peak.** Everyone arrives at the lobby and travels up, each to a floor chosen at random among the floors the group serves (equal floor populations).
- Arrivals follow a Poisson process at the target demand: the target handling capacity (12% of the population in 5 minutes by default) spread evenly over time.
- Passengers per car: rated load ÷ 75 kg, rounded down (EN 81-20, unverified). ASME sizes cars by platform area instead, which the checklist checks as a car-size rule. The sizing formula assumes cars leave the lobby 80% full on average.
- Design targets by default (office): interval at most 30 s, handling capacity at least 12% of the population per 5 minutes. Both can be changed.
- **Lunch and two-way traffic** are simulated for every design as well, but they don't size it (ADR-0024). Trips are up from the lobby, down to it, or between two floors above it, with floors chosen at random as above:
  - **Lunch peak:** 45% up, 45% down, 10% between floors, at the up-peak target demand.
  - **Mid-day two-way:** 40% up, 40% down, 20% between floors, at 75% of it.

  These mixes are assumptions from CIBSE Guide D practice for offices (unverified). If the cars can't keep up with one, the verdict gives advice, not a failure.
- **Measures, for each traffic:** the people carried per 5 minutes (peak throughput), the average and 95th percentile wait (arrival at the landing to boarding), and the average travel time (arrival at the landing to leaving the car: the wait plus the ride).
- Not modelled yet: down-peak, a different population per floor, and individual passenger traits (mobility aids, luggage).

## Cars, motion and doors

- Each trip is a jerk-limited S-curve: rated speed as chosen, acceleration 1.0 m/s², jerk 1.5 m/s³.
- Doors take 2.0 s to open and 2.0 s to close. The motor starts 0.5 s after the doors close. Each passenger takes 1.2 s to board or alight.
- Doors stay open at least 3 s for a car call and 5 s for a hall call (unverified typical values).
- Car sizes not entered by the architect default to the ISO 4190-1 typical size for the rated load, and the checklist marks them as assumed.
- The simulation runs in fixed 0.1 s steps with a seeded random generator: the same inputs and seed always give the same result.

## Sizing and the recommendation

- **Formulas:** the up-peak round trip time, interval, 5-minute handling capacity, average waiting time and average travel time follow CIBSE Guide D / Barney. The flight times use the same S-curve motion as the simulation. The textbook round trip is kept for comparison.
- **Search:** groups of 1 to 8 cars, 630 / 800 / 1,000 / 1,250 / 1,600 kg, 1.0 to 6.0 m/s. Only car sizes that pass the chosen code's accessibility rules are proposed. Among the designs that meet the targets, the recommendation has the fewest cars, then the smallest load, then the slowest speed.
- **Fire service cars (ADR-0029):** when the recommended cars can't be the fire service cars the code asks for, two ways are offered: the code-minimum separate fire service cars beside the group, or the group's cars as stretcher cars large enough to serve as them, sized again for the targets. Hoistways count every car, a proxy for core area; machine rooms, pits and fire service lobbies are not modelled. With the group's cars as fire service cars, firefighters take two of them in a fire (one under EN 81).
- **Zoning:** a building one group can't serve is split into up to 4 zones from the main lobby, each a separate group with an express run through the lower zones and one car size for the building. Zones share only the lobby, which is assumed never to crowd.
- **Simulation check:** in the web app and the `check` command, each design is simulated with 10 seeds: 10 minutes of warm-up, 30 minutes measured, and up to 30 minutes to deliver everyone. The `validate` command uses 20 seeds and 60 minutes. The report states the runs it used. The formula is about 13% optimistic because it leaves out the minimum door dwell (ADR-0005), so **the verdict uses the simulation**: the simulated interval must meet the target, and at least 98% of the demand must be carried with no lasting queue.

## Safety scenarios

- **One car out of service:** the design is simulated at the target demand with one fewer car. This is advisory good practice, not a code requirement, so a shortfall warns but never fails the design.
- **The fire** (ADR-0027): one fire, on the fire floor entered in Code & fire strategy (the top floor if blank). It does not spread. Firefighters' crews stage on the floor below it.
- **Phase I fire recall:** the alarm sounds after 10 minutes of up-peak. Every car cancels its calls, returns to the lobby and opens its doors; nobody else boards, so people still at landings must use the stairs. The results are the time until the last car is recalled (30-minute limit) and the people left at landings.
- **Phase II firefighter service:**
  - Firefighters are at the lobby when the alarm sounds. They take each fire service car as soon as it is recalled and open, and ride it nonstop to the floor below the fire. The fire service cars are two of the group's cars under IBC and one under EN 81 (cars 1 and 2 of the group serving that floor), or the separate fire service cars, simulated on their own at their own speed.
  - The result is the time from the alarm until every crew is below the fire. Their own time to reach the building comes on top. Codes set no time limit, so it is measured, not judged.
- **Evacuation by elevator:**
  - Everyone is on their floor and ready at once. No pre-movement time, no stair use, and unlimited lobby discharge.
  - The cars empty the fire floor first, then the floors above it nearest first (smoke rises), then the floors below from the top down.
  - The fire service cars are held at the lobby for firefighters from the start, the conservative case. This run is judged against the evacuation time the architect declares; codes set no limit.
  - Every car and ordinary collective control are simulated for comparison. Results: 50%, 90% and 100% of occupants out, the fire floor and the top floor clear.
  - A further run has only the cars standby power can run (below).
- **Power loss on standby power** (ADR-0026, ADR-0027):
  - The power fails across the building after 10 minutes of up-peak. Every car stops where it is, with its riders. A car already recalled stays parked with its doors open.
  - Standby power starts 60 s later, the most IBC Type 60 standby power allows.
  - It is simulated for every supply, from one car of each group at once to every car. The project's is the declared number; without a declaration, it is assumed to run the group's fire service cars, at least one, and the report says it is assumed.
  - A firefighters' car gets standby power first, then the car with the most riders. Each car goes to the lobby, where everyone gets out. Riders in a car stopped at a landing count as trapped until it is lowered.
  - Then those cars run a limited service, estimated with the up-peak formulas for that many cars: its interval and the share of the morning demand it carries. This is information, not part of the verdict.
  - The power of a supply is the number of cars it runs times one car's peak electrical demand going up full (from the energy model's typical values). Motor starting current, other loads, generator derating and margins are left to the electrical engineer. There is no load shedding or fuel limit.
  - Evacuation on standby power alone is simulated like the judged evacuation, with the fire service cars held among the standby cars. If it misses the target, the design fails, and the smallest supply that meets the target is offered as the fix.
- Not modelled yet: firefighters' response time, smoke spread, door and sensor faults, and stair evacuation.

## Energy use and operating cost

An estimate for comparing designs and budgeting, not a guaranteed consumption (ADR-0025). It is information for the owner and never changes the verdict.

- **Each simulated trip** is costed from its S-curve motion, its direction and the people aboard:
  - the car weighs 1.2 × the rated load, and the counterweight weighs the car plus 45% of the rated load;
  - a passenger weighs 75 kg;
  - friction is 2% of the moving weight;
  - the drive is 80% efficient both ways.

  Speeding up, cruising and braking are netted separately. Standard drives burn braking energy in a resistor; regenerative drives return it, and it is subtracted.
- **A year:**
  - passenger trips = population × trips per person a day × operating days. The presets set office 4 on 250 days, hotel 4 on 365 and residential 3 on 365; the architect can change them.
  - Energy per trip mixes a day's traffic: a quarter like the morning up-peak, half like the lunch peak and a quarter like mid-day two-way.
  - Standby is 150 W a car, all year. Separate fire service cars count for standby and maintenance only.
- **Cost** is energy × the electricity price entered, plus maintenance per car per year, in the currency entered. Defaults: 0.15 per kWh and 5,000 per car.
- All of these are typical values written from memory (unverified). Not modelled: car lighting and fans while moving, an ISO 25745 energy class, and down-peak traffic.

## What the checklist can and can't say

- A rule passes or fails only on facts the simulator measured or the architect declared. A missing fact gives **needs input**, never a pass.
- Declared facts are tri-state: an unanswered question is not a "no".
- Every item is marked unverified, and the report, comparison and checklist all carry the same disclaimer.

## Code rules modelled

<!-- rules:begin: generated from compliance/rules by `go test ./compliance -update`; do not edit by hand -->
18 ASME A17.1 / IBC, 17 EN 81 / ISO 8100, 5 design guidance rules. Every clause is **unverified** until checked against the adopted edition; *declared* marks a fact the architect answers in the Code & fire strategy card; the rest are measured from the design or the simulations.

### ASME A17.1 / IBC (`asme-ibc`)

Editions: ASME A17.1-2019 / IBC 2021 / ICC A117.1-2017 (editions assumed; adopted editions vary by jurisdiction).

| Topic | Rule | Clause (unverified) | Applies when | Checked as |
|---|---|---|---|---|
| Fire service access elevators | Where an occupied floor is more than 120 ft (36.6 m) above the lowest fire department vehicle access, each fire service access elevator is rated at least 3,500 lb (1,588 kg). | IBC 2021 §3007.1, §3007.2 | top occupied floor height above the fire service access level more than 36.58 m | fire service car rated load at least 1588 kg |
| Fire service access elevators | Where an occupied floor is more than 120 ft (36.6 m) above the lowest fire department vehicle access, at least two elevators (or every elevator, if fewer) are fire service access elevators. | IBC 2021 §3007.1 | top occupied floor height above the fire service access level more than 36.58 m | number of fire service cars at least the fire service cars required (two, or every elevator if fewer) |
| Fire service access elevators | Where an occupied floor is more than 120 ft (36.6 m) above the lowest fire department vehicle access, every floor is served by the fire service access elevators, so firefighters can reach any floor from the access level. | IBC 2021 §3007.1 | top occupied floor height above the fire service access level more than 36.58 m | the fire service cars serve every floor: yes |
| Fire service access elevators | Each fire service access elevator opens into an enclosed lobby of at least 150 sq ft (13.9 m²), at least 8 ft (2.44 m) in every direction, with direct access to an exit stair. | IBC 2021 §3007.6 | top occupied floor height above the fire service access level more than 36.58 m | enclosed fire service elevator lobby next to an exit stair on every floor *(declared)*: yes |
| Fire service access elevators | Water from sprinklers outside the fire service elevator lobby is kept out of the fire service access elevator hoistway by an approved method. | IBC 2021 §3007.3 | top occupied floor height above the fire service access level more than 36.58 m | the fire service elevator hoistway is protected from firefighting and sprinkler water (drainage, sealed lobby or protected equipment) *(declared)*: yes |
| Standby power | In a high-rise (occupied floor more than 75 ft / 22.9 m above fire department access), elevators, including fire service access and occupant evacuation elevators, run on standby power, with emergency power operation per ASME A17.1. | IBC 2021 §403.4.8, §3003.1, §3007.8; ASME A17.1-2019 §2.27.2 | top occupied floor height above the fire service access level more than 22.86 m | standby power serves the elevators *(declared)*: yes |
| Standby power | Standby power runs the fire service access elevators together: where they are cars of the passenger group, it runs at least that many of the group's cars at once. | IBC 2021 §3007.8 | top occupied floor height above the fire service access level more than 36.58 m | cars of each group that standby power runs at once *(declared)* at least the fire service cars that are cars of the passenger group (none when separate fire service cars are provided) |
| Fire recall and firefighter operation | Every automatic elevator has Phase I emergency recall and Phase II emergency in-car operation, with a designated and an alternate recall level. | ASME A17.1-2019 §2.27.3; IBC 2021 §3003.2 | always | Phase I recall and Phase II firefighter operation specified on every car, with designated and alternate recall levels *(declared)*: yes |
| Fire recall and firefighter operation | Smoke detectors in each elevator lobby, machine room and hoistway (where required) start Phase I recall automatically. | ASME A17.1-2019 §2.27.3.2; IBC 2021 §907.3.3; NFPA 72 §21.3 | always | smoke detection in elevator lobbies, machine rooms and hoistways initiates recall *(declared)*: yes |
| Hoistway and lobbies | In a high-rise, elevator hoistway openings are protected against smoke by an enclosed elevator lobby, additional rated doors or hoistway pressurization. | IBC 2021 §3006.2, §3006.3 | top occupied floor height above the fire service access level more than 22.86 m and floors including the lobby more than 3 | hoistway openings protected (enclosed lobby, extra rated doors or pressurization) *(declared)*: yes |
| Hoistway and lobbies | Where four or more elevator cars serve the same floors, they are in at least two separate hoistway enclosures, with no more than four cars in any one. | IBC 2021 §3002.2 | cars in the group at least 4 | most passenger cars in any one hoistway enclosure *(declared)* at most the cars allowed in one hoistway (at most four, and at least two hoistways for a group of four or more) |
| Hoistway and lobbies | Where a hoistway runs more than 36 ft (11 m) between consecutive landing doors, as through an express zone, it has emergency doors so trapped passengers can be rescued. | ASME A17.1-2019 §2.11.1.2 | longest hoistway run between landing doors more than 11 m | the express hoistways have emergency doors at most 11 m apart (or an accepted alternative such as car-to-car rescue) *(declared)*: yes |
| Occupant evacuation | A building more than 420 ft (128 m) tall needs an additional exit stairway or occupant evacuation elevators. | IBC 2021 §403.5.2, §403.6.2, §3008 | top occupied floor height above the fire service access level more than 128 m | additional exit stairway provided *(declared)*: yes or passenger elevators are occupant evacuation elevators *(declared)*: yes |
| Stretcher car | A building of four or more stories needs at least one elevator, serving every floor, that takes a 24 × 84 in (610 × 2,134 mm) ambulance stretcher lying flat. | IBC 2021 §3002.4 | floors including the lobby at least 4 | longest car interior, long side at least 2134 mm and longest car interior, short side at least 610 mm |
| Car size and load | The car's floor area is no more than the code allows for its rated load, so a car full of people cannot be overloaded (A17.1 Table 2.16.1.1). | ASME A17.1-2019 §2.16.1 | always | car floor area at most the largest car floor area allowed for the rated load and fire service car floor area at most the largest fire service car floor area allowed for its rated load |
| Accessibility | Accessible passenger cars are at least 68 × 51 in (1,727 × 1,295 mm) inside with a side door, or 54 × 80 in (1,372 × 2,032 mm) or 60 × 60 in (1,524 × 1,524 mm) with any door (Table 407.4.1; the 80 × 51 in centered-door size is not checked). | ICC A117.1-2017 §407.4.1; 2010 ADA Standards §407.4.1 | always | car interior width at least 1727 mm and car interior depth at least 1295 mm; or car interior width at least 1372 mm and car interior depth at least 2032 mm; or car interior width at least 1524 mm and car interior depth at least 1524 mm |
| Accessibility | Car and hoistway doors give at least 36 in (915 mm) clear width. | ICC A117.1-2017 §407.3.6 | always | car door clear width at least 915 mm |
| Accessibility | Hall call buttons, car controls and signals meet accessibility rules: reach heights, tactile and braille markings, audible and visible signals. | ICC A117.1-2017 §407.2, §407.4.6–§407.4.9 | always | accessible car controls, hall buttons and signals specified *(declared)*: yes |

### EN 81 / ISO 8100 (`en81`)

Editions: EN 81-20/50:2020, EN 81-70:2021, EN 81-72:2020, EN 81-73:2020, EN 81-58:2018 (ISO 8100 equivalents) plus national building regulations.

| Topic | Rule | Clause (unverified) | Applies when | Checked as |
|---|---|---|---|---|
| Firefighters lift | A building with a floor more than 18 m above the fire service access level needs a firefighters lift in a firefighting shaft with a protected lobby. The height trigger is set by national regulation; 18 m is the UK value. | National regulation, e.g. UK Approved Document B Vol. 2 §17; EN 81-72:2020 (scope) | top occupied floor height above the fire service access level more than 18 m | firefighters lift is in a firefighting shaft with a protected lobby *(declared)*: yes |
| Firefighters lift | The firefighters lift is rated at least 630 kg with a car at least 1,100 mm wide and 1,400 mm deep. | EN 81-72:2020 (car size and rated load) | top occupied floor height above the fire service access level more than 18 m | fire service car rated load at least 630 kg and fire service car interior width at least 1100 mm and fire service car interior depth at least 1400 mm |
| Firefighters lift | The firefighters lift doors give at least 800 mm clear width. | EN 81-72:2020 (door width) | top occupied floor height above the fire service access level more than 18 m | fire service car door clear width at least 800 mm |
| Firefighters lift | The firefighters lift reaches the floor furthest from the fire service access level within 60 s of its doors closing. | EN 81-72:2020 (60 s travel time) | top occupied floor height above the fire service access level more than 18 m | fire service car run from the lobby to the top floor, doors closed to arrival at most 60 s |
| Firefighters lift | The firefighters lift serves every floor of the building it is provided for, so firefighters can reach any floor from the fire service access level. | EN 81-72:2020 (scope); national building regulations | top occupied floor height above the fire service access level more than 18 m | the fire service cars serve every floor: yes |
| Standby power | The firefighters lift has a fire-protected secondary power supply. | EN 81-72:2020 (secondary power supply); national regulation | top occupied floor height above the fire service access level more than 18 m | standby power serves the elevators *(declared)*: yes |
| Standby power | Where the firefighters lift is a car of the passenger group, standby power runs at least that car. | EN 81-72:2020 (secondary power supply); national regulation | top occupied floor height above the fire service access level more than 18 m | cars of each group that standby power runs at once *(declared)* at least the fire service cars that are cars of the passenger group (none when separate fire service cars are provided) |
| Firefighters lift | Electrical equipment in the firefighting shaft and car is protected from firefighting water, and water in the pit is drained or kept below the equipment. | EN 81-72:2020 (protection against water) | top occupied floor height above the fire service access level more than 18 m | the fire service elevator hoistway is protected from firefighting and sprinkler water (drainage, sealed lobby or protected equipment) *(declared)*: yes |
| Fire recall and firefighter operation | On a fire alarm signal every lift returns to the designated recall level and stays there with doors open; the firefighters lift then runs under firefighter control. | EN 81-73:2020; EN 81-72:2020 | always | Phase I recall and Phase II firefighter operation specified on every car, with designated and alternate recall levels *(declared)*: yes |
| Fire recall and firefighter operation | The building's fire detection system sends the recall signal, including the alternate level when the main level is affected. | EN 81-73:2020 (interface with the fire detection system) | always | smoke detection in elevator lobbies, machine rooms and hoistways initiates recall *(declared)*: yes |
| Hoistway and lobbies | Landing doors have the fire resistance the national regulation requires for the shaft, tested to EN 81-58. | EN 81-58:2018; national regulation | always | landing doors have the required fire resistance *(declared)*: yes |
| Hoistway | Where the distance between consecutive landing door sills exceeds 11 m, as through an express zone, intermediate emergency doors are provided (or adjacent cars have car emergency doors for rescue). | EN 81-20:2020 §5.2.3.1 | longest hoistway run between landing doors more than 11 m | the express hoistways have emergency doors at most 11 m apart (or an accepted alternative such as car-to-car rescue) *(declared)*: yes |
| Car size and load | The car's available floor area is no more than EN 81-20 Table 6 allows for its rated load, so a car full of people cannot be overloaded. | EN 81-20:2020 §5.4.2.1 (Table 6) | always | car floor area at most the largest car floor area allowed for the rated load and fire service car floor area at most the largest fire service car floor area allowed for its rated load |
| Accessibility | Cars are at least Type 2 (1,100 × 1,400 mm, 630 kg), so a wheelchair user and a companion fit. | EN 81-70:2021 (car types) | always | car interior width at least 1100 mm and car interior depth at least 1400 mm |
| Accessibility | Car and landing doors give at least 800 mm clear width. | EN 81-70:2021 (door width) | always | car door clear width at least 800 mm |
| Accessibility | Controls, signals and handrails meet EN 81-70: reach heights, tactile markings, audible and visual signals. | EN 81-70:2021 (controls and signals) | always | accessible car controls, hall buttons and signals specified *(declared)*: yes |
| Stretcher car | Where national rules require stretcher or evacuation use, the firefighters lift is at least 1,000 kg with a 1,100 × 2,100 mm car. | EN 81-72:2020 (car size for stretcher use); national regulation | national rules require a stretcher-size firefighters lift *(declared)*: yes | fire service car interior long side at least 2100 mm and fire service car interior short side at least 1100 mm |

### Design guidance (`guidance`)

Applied under every code family. Advisory rules show as warnings and never make a design "not ready" (ADR-0010).

| Topic | Rule | Clause (unverified) | Applies when | Checked as |
|---|---|---|---|---|
| Capacity | At morning up-peak the group meets the interval and 5-minute handling capacity targets. | Design guidance: CIBSE Guide D (not a code requirement) | always | up-peak interval at most the target interval and 5-minute handling capacity at least the target handling capacity |
| Redundancy (advisory) | With one car out of service (maintenance or breakdown), the remaining cars still carry the target demand. | Design guidance: good practice for high-rise groups (not a code requirement) | always | share of the target demand carried with one car out of service at least 98% |
| Redundancy (advisory) | With one car out of service, the interval stays within the target. | Design guidance: good practice for high-rise groups (not a code requirement) | cars in the group at least 2 | simulated interval with one car out of service at most the target interval |
| Occupant evacuation | Everyone above the lobby can be evacuated by elevator, the fire floor and the floors nearest it first, with the fire service cars held for firefighters, within the time the fire strategy allows. Codes set no single limit; the target comes from the fire engineer. | Fire strategy: IBC 2021 §3008 and CEN/TS 81-76 permit evacuation by lift but set no time | always | simulated time to evacuate everyone by elevator, fire floor first, with the fire service cars held for firefighters at most the evacuation time target agreed with the fire engineer |
| Occupant evacuation | After a power failure, standby power runs enough cars that evacuation by elevator, fire floor first, with the fire service cars among them held for firefighters, still meets the target. | Fire strategy: the power fails and only standby power runs the elevators (emergency power operation, ASME A17.1-2019 §2.27.2; EN 81-72) | always | cars of each group that standby power runs at once *(declared)* at least 1 and simulated time to evacuate everyone by elevator on standby power, fire floor first, with only the declared cars of each group running and the fire service cars among them held for firefighters at most the evacuation time target agreed with the fire engineer |
<!-- rules:end -->
