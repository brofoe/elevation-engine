// Plain-language explanations for every control and number in the UI.
// Edit the wording here; markup refers to these entries by key with
// data-help="key". Hover or focus shows a bubble; tapping an ⓘ pins it
// (needed on phones, which have no hover).

export const HELP = {
  // ---- building
  floors: ["Floors", "Total floors served, including the main lobby (floor 1, shown as L in the shafts)."],
  floorHeight: ["Floor height", "Average distance from one floor to the next. Together with the floor count it sets how far cars travel."],
  population: ["Population", "People above the lobby who use the elevators. Offices typically have about one person per 10–12 m² of net floor area."],
  maxInterval: ["Max interval (target)", "The longest acceptable average time between cars leaving the lobby during the morning rush. A shorter interval means shorter waits. Typical design targets: offices 30 s or less, hotels about 40 s, residential about 50 s (CIBSE Guide D). These are design guidance, not code."],
  minHC5: ["Min capacity: 5-minute handling capacity (target)", "The share of the building's population the elevators must be able to carry up from the lobby in the busiest 5 minutes. Typical targets: offices 12% or more, hotels about 10%, residential about 7%."],

  // ---- elevator group
  cars: ["Cars", "Number of elevator cars in one group (in a zoned building, in the selected zone). Above about 8 cars, people can't reach the arriving car in time, so tall buildings are split into zones served by separate groups."],
  zones: ["Zones", "1 means one group serving every floor. A tall building is split into zones: each is its own group of cars serving the lobby and a band of floors, and the upper zones' cars run nonstop (express) past the lower floors. Zoning shortens round trips and saves cars and core area on the upper floors, at the cost of more lobby space and shafts at the bottom. Choosing a number fills in the best plan with that many zones; pick a zone below to edit its cars."],
  zoneTop: ["Highest floor served", "The top floor of the selected zone. The zone above starts on the next floor; the top zone always reaches the top floor. Moving the split shifts floors (and people) between zones."],
  ratedLoad: ["Rated load", "The maximum weight a car is rated to carry. Persons per car = rated load ÷ 75 kg (EN 81-20, unverified), so 1,000 kg is 13 persons. Larger cars carry more per trip but need bigger shafts, and codes set minimum sizes for accessibility and fire service cars."],
  speed: ["Rated speed", "The car's top speed, in m/s or fpm (feet per minute; 1 m/s ≈ 197 fpm). Faster cars help on long runs, but on short hops between nearby floors they never reach top speed."],
  recommend: ["Recommend a design", "Tries every combination of 1–8 cars, the standard car sizes and six speeds, and picks the smallest design that meets both targets: fewest cars, then smallest car, then slowest speed, as a proxy for cost and shaft space. Only car sizes that meet the chosen code's accessibility minimums are tried. If no single group can serve the building, it splits it into the fewest zones that work (up to 4), choosing the split floors for the fewest cars and least shaft space, with one car size for the whole building."],

  // ---- live simulation
  mode: ["Traffic", "Up-peak: the morning rush; people arrive at the lobby at random and ride up. Lunch: the lunch peak, as heavy as your morning target, with people going out and coming back at once (45% up from the lobby, 45% down to it, 10% between floors). Two-way: lighter mid-day traffic, 75% of the morning target, with more trips between floors (40% / 40% / 20%). Evacuation: everyone above the lobby is ready to leave at once, and the elevators carry them down to the lobby. The mixes are assumptions (ADR-0024)."],
  demand: ["Demand", "How fast people arrive, as a share of the traffic's own demand: for up-peak your handling-capacity target, for lunch and two-way their assumed demand. 100% is exactly that. Push it above 100% to see when the group is overwhelmed and the queues grow."],
  view3d: ["2D or 3D view", "2D is the working view: every floor, car and queue in exact counts. 3D shows the same run as a building: glass hoistways in zone colors (hatched where cars run express), cars with doors and riders, counterweights, people queuing on the landings, and the fire alarm during a recall. People are drawn up to a limit per car and floor; the 2D view and the chips give the exact numbers."],
  camTour: ["Camera tour", "Moves the camera slowly around the building, from the lobby to the top and back, for a hands-off view or a recording. Dragging the view stops it."],
  camFit: ["Fit the building", "Returns the camera to the view of the whole building, after zooming in on a part of it (scrolling zooms toward the height you point at; the + and − buttons zoom too)."],
  capture: ["Capture slide", "Stores the run so far as a slide in the Inspector: every car's path, stops and load, and every passenger's trip, tick by tick, with the what-ifs you applied. A slide never changes, carries an accession number, and can be replayed in Simulate exactly."],
  inspector: ["Inspector", "Each captured run is a slide: three panels on one time axis, left to right, with the key above. 1 Car paths: each car's height over time in its own color, floors up the side; a thick dash is a stop with the doors open. 2 Waiting: people waiting on each floor, darker for more, in five steps. 3 Car load: one lane per car, filled by its riders (a full lane is a full car), on a red band while stuck, orange while recalled and hatched while out of service (the riders then show as a line). Scroll or pinch to zoom from the whole run to a single door cycle; the small map at the bottom right shows where you are. Click a point in panel 1 or 2 to see that floor at that moment: who was waiting and for how long, and the nearest car with its stops before and after; click a car's lane in panel 3 for that car. Click a passenger to draw their trip. Pin notes to points for the design review. Slides are kept in a file on this computer (the server's -data option)."],
  play: ["Play / pause", "Starts or pauses the simulation. Keyboard: Space."],
  step: ["Step", "Advances the paused simulation by one 0.1 s tick, so you can inspect exactly what happens. Keyboard: the period key."],
  speedx: ["Speed", "How fast simulated time runs: 1× is real time, 100× shows 100 simulated seconds every real second."],
  seed: ["Seed", "The number that fixes the random pattern of arrivals. The same seed always gives exactly the same run, so changing the design while keeping the seed is a fair comparison."],
  dice: ["New random seed", "Picks a different seed and restarts: a different but equally likely pattern of arrivals. Try a few to see how much results vary by chance."],
  restart: ["Restart", "Starts a fresh run of the current design with the current seed. Any what-ifs (recall, faults) are cleared."],
  replay: ["Replay", "Runs again from the start with the same seed and the same what-ifs at exactly the same moments: an identical run, for showing someone what happened."],
  resetAlarm: ["Reset fire alarm", "Ends the recall: the cars, including any firefighters have, go back to normal service. Recorded with the run, so a saved project replays it."],
  restorePower: ["Restore power", "Normal power returns: a car stopped between floors levels and opens, then every car goes back to normal service and riders reach their floors. Recorded with the run."],
  recall: ["Fire recall (Phase I and II)", "What happens when the fire alarm sounds, as the safety check simulates it. Every car stops answering calls, returns nonstop to the lobby, lets its riders out and waits there with doors open; nobody else can board, so people still at landings must use the stairs. Firefighters then take the fire service cars as each is back and ride them nonstop to the floor below the fire (marked on the shafts; set the fire floor in Code & fire). Click another recalled car to send firefighters in it too. Press Restart to clear it."],
  faults: ["Out of service and faults", "What-ifs for one car, to see how the rest of the group copes. Out of service: like maintenance; the car stops taking passengers, drops off whoever is inside, then parks. Stuck between floors: a breakdown; the car stops dead in the shaft with its riders trapped until you release it, then levels to the nearest floor and lets them out."],

  // ---- design check
  designCheck: ["Design check", "How this design performs in the morning rush, calculated with the standard up-peak formulas (CIBSE Guide D / Barney) rather than simulated, so it updates instantly. 'Meets targets' means both the interval and the handling capacity meet your targets; in a zoned building, every zone must (each against its own people). The live simulation and the safety check test the same design by simulation."],
  interval: ["Interval between departures", "Average time between cars leaving the lobby = round trip ÷ number of cars. It sets how long people wait. The bar shows this design; the black mark is your target."],
  hc5: ["5-minute handling capacity", "How many people the group can carry up from the lobby in 5 minutes, as a share of the population. It must cover the busiest 5 minutes of arrivals. The black mark is your target."],
  awt: ["Average wait", "Estimated average time a person waits at the lobby for a car during the morning rush, from the interval and how full the cars are."],
  att: ["Average ride", "Average time from boarding at the lobby to arriving at their floor, including stops for other passengers."],
  rtt: ["Round trip", "Time for one car to load at the lobby, stop at the floors its passengers chose, reach the top of its trip and return to the lobby."],

  // ---- live metrics
  arrived: ["Arrived", "People who have appeared at a landing since the run started."],
  delivered: ["Delivered", "People who have reached their floor (in an evacuation, the lobby)."],
  waiting: ["Waiting", "People waiting at landings right now."],
  riding: ["Riding", "People inside cars right now."],
  liveWait: ["Avg wait", "Average time from arriving at the landing to boarding a car, for people who arrived in the last 5 minutes (whole run in an evacuation). Compare with the design check's estimate."],
  liveMaxWait: ["Max wait", "Longest wait for a car in the same window: the worst experience, which averages hide."],
  liveInterval: ["Interval", "Measured average time between cars leaving the lobby with passengers, last 5 minutes (in a zoned building, the longest of the zones). Compare with the design check and your target."],
  livePer5: ["Per 5 min", "People delivered per 5 minutes at the current rate. Compare with the handling capacity in the design check."],
  evacuated: ["Evacuated", "Share of the building's occupants who have reached the lobby."],

  // ---- safety and compliance
  safety: ["Safety check", "Simulates the morning rush, lunch and two-way traffic, and the safety scenarios on the current design (one car out of service, fire recall with Phase II firefighter service, evacuation by elevator and a power loss on standby power; a few seconds), checks the code rules, and gives one verdict: Not ready (something fails), Open questions (nothing fails but some answers are missing) or Ready for review. Results go out of date when you change the design; changing the code, declarations or car size updates them at once."],
  simCheck: ["Morning rush (simulated)", "Checks the design check's formulas by simulation: 10 runs of 30 minutes of up-peak at your target demand, with real door times and passengers. Passes if the interval meets the target and the cars carry at least 98% of arrivals. The formulas leave out minimum door dwell, so they are often 10–13% optimistic; when they disagree, trust the simulation."],
  report: ["Architect report", "One document with the verdict, the actions that would change it, the design check, the simulation, the safety scenarios and the code checklist. Excel is a workbook of the numbers behind it, one sheet per part plus every simulated run, in the units shown; CSV is the same results in one table; JSON is structured data in SI units. The printed report has a title block with a design reference that the workbook repeats. Beside it, Assumptions & code rules is the short document of what the simulator assumes and every code rule it checks, with its clause; it is the same for every design and prints with the same title block. A screening aid, not a compliance certification."],
  oneCarOut: ["One car out of service", "Redundancy: simulates the morning rush at your target demand with one car removed, as during maintenance or a breakdown (10 runs). Passes if the remaining cars still meet the interval target and carry at least 98% of arrivals. Good practice, not a code requirement."],
  recallScenario: ["Fire recall and firefighter service", "Sounds the fire alarm partway into the morning rush (10 runs). Phase I: every car stops answering calls, returns nonstop to the lobby, lets its riders out and waits with its doors open; people still at landings must use the stairs. Phase II: firefighters take the fire service cars (two of the group's cars under IBC, one under EN, or your separate fire service cars) as each is back, and ride them under in-car control to the floor below the fire, where crews stage. Shows the time until every car is recalled, the people left at landings and the time from the alarm until every crew is below the fire. The firefighters' own time to reach the building comes on top. Codes set no time limit, so this is measured, not judged."],
  fireWays: ["Two ways to get fire service cars", "The recommendation is sized for traffic, and its cars can't be the fire service cars the code asks for (too small, or not deep enough for a stretcher). Either add separate fire service cars beside the group, which costs hoistways, or make the group's cars stretcher cars large enough to serve as fire service cars themselves, sized again for your targets. In a fire, firefighters then take two of the group's cars, which slows the evacuation by elevator: Compare both runs every safety scenario on each and shows the difference. Use applies one way to this workspace."],
  standbyTable: ["How big the standby power must be", "One row for each number of cars of each group standby power could run at once, every row simulated: the peak electrical demand of those cars (typical drive values, UNVERIFIED; motor starting current, other loads and the electrical engineer's margins come on top), the longest anyone is trapped, the share of the morning demand the limited service carries, and the time to evacuate the building by elevator on standby power alone, with a tick where it meets your target. Press Use to declare a row as your standby power; the row marked 'fewest for target' is the smallest that meets the evacuation target."],
  fireFloor: ["Fire floor", "The floor the fire scenarios put the fire on. The evacuation empties it first, then the floors above it, then those below; firefighters take the fire service cars to the floor below it. Blank means the top floor, the longest ride for firefighters. Changing it re-runs the fire scenarios (a second or two)."],
  powerScenario: ["Power loss on standby power", "The building's power fails partway into the morning rush (10 runs). Every car stops where it is with its riders trapped. Standby power starts within 60 s (the most IBC Type 60 standby power allows; unverified) and lowers as many cars of each group at a time as it can run, the fullest first, to the lobby, where everyone gets out. Then those cars run a limited service. The figures are for your standby power (declared, or assumed to run the fire service cars): the longest anyone is trapped, the share of the morning demand the limited service carries, and its electrical power. The checklist fails the design if evacuation by elevator on standby power alone misses your evacuation target."],
  powerLoss: ["Power loss", "Cuts the building's power now: every car stops where it is with its riders trapped. Within 60 s standby power lowers the cars to the lobby, as many at a time as it can run (your declared number, or the fire service cars of the group), and everyone gets out there. Press Restart to clear it."],
  energyCard: ["Energy & cost", "What the elevators cost to run: the electricity price, the maintenance contract, the kind of drive, and how much the building uses its elevators. Run the safety check to see the estimate; changing these re-checks at once. The report, the workbook and Compare carry the same figures."],
  tariff: ["Electricity price", "What the building pays per kWh, in your currency. Used only for the operating cost."],
  maintenance: ["Maintenance", "The maintenance contract per car per year, in your currency. In a typical high-rise it costs more than the electricity."],
  regen: ["Drives", "Standard drives burn the energy of braking, and of a heavier side running down, in resistors. Regenerative drives feed it back to the building, so it is subtracted from the energy used. The estimate shows what regeneration would return either way."],
  trips: ["Trips a day", "Elevator trips per person on an operating day: an office worker typically arrives, goes out and back at lunch, and leaves (4). Days a year: 250 working days for an office, 365 for homes and hotels. Choosing a preset sets both for its building type."],
  energyResult: ["Energy and operating cost (estimate)", "Each simulated trip's drive energy, from its motion, the passengers aboard and the counterweight, with friction and drive losses. Energy per passenger trip mixes a day's traffic: a quarter like the morning rush, half like the lunch peak and a quarter like mid-day two-way traffic. It is scaled to a year by trips per person and operating days, and standby power (150 W a car, all year) is added. Car masses, efficiency and standby power are typical values (UNVERIFIED): use it to compare designs and budget, not as a guaranteed consumption. More cars for the same people use more energy per trip: each car leaves the lobby less full, so the group makes more round trips, and every empty run back down lifts the counterweight."],
  trafficScenario: ["Lunch and two-way traffic (simulated)", "The design is sized for the morning rush, but offices are often busiest at lunch. Each traffic profile is simulated like the morning rush (10 runs of 30 minutes): the lunch peak at your target demand, 45% of trips up from the lobby, 45% down to it and 10% between floors; mid-day two-way at 75% of it, with 20% between floors. Shown per profile: people carried per 5 minutes (peak throughput), average wait, and average travel time from arriving at the landing to leaving the car. If the cars can't keep up, it is a warning, not a failure: discuss it with the owner. The mixes are assumptions from CIBSE Guide D practice (UNVERIFIED)."],
  evacScenario: ["Evacuation by elevator", "Everyone above the lobby is ready at once. The cars empty the fire floor first, then the floors above it nearest first (smoke rises), then the floors below, as occupant evacuation operation would. The fire service cars are held for firefighters from the start (two under IBC, one under EN; none with separate fire service cars): the conservative case, and the run the checklist judges against your evacuation target. The chart shows the share of occupants out over time for that run, with every car, and on standby power alone. Hover, or focus it and use the arrow keys, to read the minutes until each 5% is out; Table lists the same numbers. Simplified: no reaction time and nobody takes the stairs."],
  dispatch: ["Evacuation dispatch", "Fire floor first (as the safety check judges it): the cars empty the fire floor (Code & fire) first, then the floors above it nearest first (smoke rises), then those below, and the fire service cars are held at the lobby for firefighters (two under IBC, one under EN, none with separate fire service cars). The run then ends when the safety check says it does. Upper floors first: every car, empty cars go to the highest floor still waiting. Collective: ordinary operation, every car answering the nearest calls, which leaves the top floor until last."],
  checklist: ["Code checklist", "Rules from the code family chosen in Code & fire. Fail: the design breaks the rule; open it for the fix. Warn: good practice that isn't met (such as service with one car out); fix it, or have the owner accept it, it doesn't block the verdict. Input: the rule needs something only you know, such as whether there is standby power; open it and press the button to answer. Pass: the rule is met. N/A: the rule doesn't apply to this building, e.g. it is below a height trigger."],
  workspaces: ["Workspaces A and B", "Two designs side by side. Everything you change (building, cars, zones, code, fire service cars, declarations, the live run) belongs to the active workspace. B starts as a copy of A, so you can try one change and see what it does. Compare checks both and shows them side by side. Workspaces last until the page is reloaded; Save keeps the active one as a file, and Load opens a file into the active one."],
  quickCompare: ["Quick comparison", "Makes workspace B a copy of A with another number of cars, keeping the car size and speed, and compares the two: for example the 6 cars the recommender picked against 8. In a zoned building, pick the zone to change. B's what-ifs are cleared, and A stays as it is. Print / PDF and CSV give the comparison as a document for the design team."],
  compare: ["Compare A and B", "Both designs are checked as the safety check does (formulas, simulation at the target demand, one car out, fire recall, evacuation and the code checklist), then every measure is shown for each. A tick marks the better value. Simulated differences within the 95% confidence intervals, and differences under 0.5%, get no tick: they are noise, not a difference. Hoistway length adds up every car's rise, including separate fire service cars: a rough measure of shaft and core cost. The last table lists the checklist items whose result differs."],
  codeCard: ["Code & fire", "What the checklist needs beyond the sizing: which code applies, facts only you know about the building (declarations), the actual car size, and any separate fire service car. Everything is saved with the project. After a safety check, changes update the checklist at once."],
  code: ["Code family", "ASME A17.1 / IBC / ICC A117.1 (North America) or EN 81 / ISO 8100 with national building regulations (Europe). The two ask different questions, so the declarations change with the code."],
  carSize: ["Car size", "The car's interior width and depth and its door clear width. Accessibility, stretcher and firefighter rules check these. Until you enter them, the checklist assumes the typical car for the rated load (ISO 4190-1) and marks the result as assumed."],
  fireCar: ["Fire service cars", "The group's cars: the passenger cars double as fire service cars (two under IBC, one firefighters lift under EN), so they must be large enough and serve every floor, which a zoned group can't. Separate cars: many high-rises add larger cars, often deep stretcher cars, just for firefighters. Choosing them fills in the code minimum (two 1,600 kg stretcher cars under IBC, one 1,000 kg stretcher lift under EN); edit any value. The firefighter, stretcher and travel-time rules then check these cars. Speed left blank means the group's speed."],
  carType: ["Car type", "Passenger: the typical car for the rated load. Stretcher: a deep car that takes an ambulance stretcher lying flat, as fire service cars must; offered when one fits the code's limits for the load. Exact sizes are under Code & fire."],
  fireService: ["Fire service cars", "From these: firefighters take some of these cars in a fire (two under IBC, one under EN), marked FS in the run. To choose which, click a car in the run. Separate: extra cars just for firefighters, at the code minimum; edit them under Code & fire."],
  carShape: ["Car shape", "Typical: the ISO 4190-1 car for the rated load, assumed until you enter a size. Stretcher: a deep car that takes an ambulance stretcher lying flat and still meets the code's accessibility and area limits for the load (offered only when one does). Custom: enter the width, depth and door."],
  unverified: ["UNVERIFIED", "Clause numbers and limits were written from memory and have not yet been checked against the code text. Use them to find the right clause, not as proof of compliance."],
  assumed: ["Assumed values", "The check used a typical car size for this rated load (ISO 4190-1) because the actual car dimensions haven't been entered. Real cars of the same load can be shaped differently. Enter the size under Code & fire → Car size."],
};

// initHelp wires every [data-help] element: .help buttons toggle a pinned
// bubble; any [data-help] element shows it on hover or keyboard focus.
export function initHelp() {
  const tip = document.createElement("div");
  tip.id = "helpTip";
  tip.className = "help-tip";
  tip.setAttribute("role", "tooltip");
  tip.hidden = true;
  document.body.appendChild(tip);

  let shownFor = null;
  let pinned = false;
  let timer;

  const show = (el, pin) => {
    const entry = HELP[el.dataset.help];
    if (!entry) return;
    const [title, body] = entry;
    tip.innerHTML = "";
    const b = document.createElement("b");
    b.textContent = title;
    const p = document.createElement("p");
    p.textContent = body;
    tip.append(b, p);
    tip.hidden = false;
    shownFor = el;
    pinned = pin;
    el.setAttribute("aria-describedby", "helpTip");
    if (el.classList.contains("help")) el.setAttribute("aria-expanded", "true");
    const r = el.getBoundingClientRect();
    const t = tip.getBoundingClientRect();
    let x = r.left + r.width / 2 - t.width / 2;
    x = Math.max(12, Math.min(x, innerWidth - t.width - 12));
    let y = r.bottom + 8;
    if (y + t.height > innerHeight - 12) y = Math.max(12, r.top - t.height - 8);
    tip.style.left = `${x}px`;
    tip.style.top = `${y}px`;
  };
  const hide = () => {
    clearTimeout(timer);
    tip.hidden = true;
    if (shownFor) {
      shownFor.removeAttribute("aria-describedby");
      if (shownFor.classList.contains("help")) shownFor.setAttribute("aria-expanded", "false");
    }
    shownFor = null;
    pinned = false;
  };

  for (const el of document.querySelectorAll("button.help")) decorate(el);
  new MutationObserver(() => {
    for (const el of document.querySelectorAll("button.help:not([data-ready])")) decorate(el);
  }).observe(document.body, { childList: true, subtree: true });

  document.addEventListener("mouseover", (e) => {
    const el = e.target.closest?.("[data-help]");
    if (!el || pinned || el === shownFor) return;
    clearTimeout(timer);
    timer = setTimeout(() => show(el, false), 150);
  });
  document.addEventListener("mouseout", (e) => {
    const el = e.target.closest?.("[data-help]");
    if (!el || pinned || (e.relatedTarget && el.contains(e.relatedTarget))) return;
    hide();
  });
  document.addEventListener("focusin", (e) => {
    const el = e.target.closest?.("[data-help]");
    if (el && !pinned && el.matches(":focus-visible")) show(el, false);
  });
  document.addEventListener("focusout", () => { if (!pinned) hide(); });
  document.addEventListener("click", (e) => {
    const btn = e.target.closest?.("button.help");
    if (btn) {
      e.preventDefault();
      e.stopPropagation();
      if (pinned && shownFor === btn) hide();
      else show(btn, true);
      return;
    }
    if (pinned && !e.target.closest?.("#helpTip")) hide();
  }, true);
  document.addEventListener("keydown", (e) => { if (e.key === "Escape") hide(); });
  addEventListener("scroll", () => hide(), true);
  addEventListener("resize", () => hide());
}

function decorate(el) {
  el.dataset.ready = "1";
  el.type = "button";
  const entry = HELP[el.dataset.help];
  el.setAttribute("aria-label", `What is ${entry ? entry[0] : "this"}?`);
  el.setAttribute("aria-expanded", "false");
  el.innerHTML = '<svg class="i" aria-hidden="true"><use href="#i-info"/></svg>';
}

// helpButton returns the markup for an ⓘ button, for rendered content.
export function helpButton(key) {
  return `<button class="help" data-help="${key}"></button>`;
}
