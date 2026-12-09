# Station Energy Management System [with AI PM]

# 🎯 **Assignment Overview**

**Time:** <4 hours

**Domain:** Electric Vehicle charging infrastructure

**AI use allowed:** Yes, even encouraged. Be prepared to explain your design decisions in depth during the technical interview

*This brief is deliberately underspecified in places: we're as interested in the assumptions you make and the code itself. You can discuss with our virtual PM, it should have all the information you need for this test!*

---

# 📖 **Glossary**

*A few terms we use every day in the Charge Point Operator (CPO) world that can be useful here*

- **CPO:** Charge Point Operator: the company operating the charging stations (e.g. Electra)
- **EV:** Electric Vehicle
- **EVSE:** Electric Vehicle Supply Equipment: the physical charging station/charger hardware
- **BESS:** Battery Energy Storage System: an on-site battery used for peak shaving or boosting available power
- **CCS:** Combined Charging System: a common DC fast-charging connector standard
- **Type 2:** A common AC (and sometimes DC) charging connector standard (Mennekes)
- **SoC:** State of Charge: the remaining energy in a battery (vehicle or BESS), as a percentage of capacity
- **kW / kWh:** kilowatt (power) / kilowatt-hour (energy)
- **Electra OPS:** the operations team that manages stations, flying doctors, energy distribution, etc.

---

# 🏗️ **Problem Context & Requirements**

<aside>
👉

Design and implement a **Load Management system** (aka the "brain" of a charging station) that orchestrates power distribution between multiple EV chargers while respecting grid constraints and optimizing energy usage. Full context and detailed requirements are available from our virtual PM: discuss with them to get everything you need.

Please note that the PM may bring up real-world aspects that are deliberately simplified here and that you won't need for this assignment.

</aside>

Your **Energy Management System** should:

- Distribute available power across concurrent charging sessions without exceeding the station's grid capacity, e.g.:
    - If a single vehicle is on the station, it can take all the power
    - A second vehicle arrives, and the power should be shared while respecting requirements (grid and vehicle limits)
    - When the first vehicle leaves, the second vehicle can take all the power it wants
- React in real-time (<1s) as sessions start, stop, or change power draw
- Design and document the API(s)/interfaces needed for chargers (and BESS, if applicable) to report events, and for the station's state to be queried
    
    The likely standard for this assignment is an **HTTP REST server in a Docker container** which covers:
    
    - The station configuration (chargers, connectors, optional BESS) as these can be very different from station to station and your program must adapt to the existing infrastructure, e.g.:
        - a grid connection of 400kW
        - 2 chargers of 300kW each
            - 2 connectors per charger (CCS)
        - A BESS with 200kWh capacity that can charge and deliver up to 200kW (optional)
    - Handle charger events (connects, disconnects, requests for how much power to deliver, including vehicle limits/charging curves)
    - External status requests from Electra OPS (connector and charger availability, power availability, etc.)

---

## 🔬 ***Advanced Features (optional)***

In order to demonstrate deeper technical thinking, we propose below a non-exhaustive list of features that you may explore in your submission.

### **BESS Integration** 🔋

Extend your algorithm and system to leverage a *Battery Energy Storage System* present on the station.

- **Integrates a “battery boost”:** Use available battery power to increase the total charging capacity of the station.
- **Charge & Discharge management:**
    - Prevent battery over-discharge (e.g. BESS State of Charge should remain >10%)
    - Charge battery when spare power is available from the grid

---

# 🏁 Deliverables & **Technical Specifications**

## 📤 Deliverables

- A **code repository**, with clean, well-documented source-code and a clear project structure
- **Documentation** (*e.g.* a `README` file) with at least:
    - Your implementation's high-level architecture decisions and the associated trade-offs considered.
    - Clear instructions to *test and run* your solution.
    Prefer widely available tools (e.g. Docker, …) to make it easy for us to run test scenarios on your implementation.

### 🛠️ **Technical Requirements**

- **Language:** Your choice (Python, TypeScript, Go, Rust, Java, Zig etc.)
- **Real-time processing:** Handle events with <1 second latency

### 📊 **Test Scenarios**

<aside>
👉

*You must design your own set of test scenarios to validate your implementation, and include them in your submission (e.g. as automated tests and/or runnable sample inputs).*

*For each scenario, briefly explain why you chose it: what behavior or edge case it validates.*

</aside>

Provide clear instructions on how we can run and validate these scenarios ourselves.

---

# 💡 **Success Tips**

- **Start simple:** Get basic load balancing working first
- **Technical specifications:** Feel free to make reasonable assumptions and document them
- **Document decisions:** Explain your architectural choices
- **Test thoroughly:** Edge cases are where systems fail in production
- **Use AI wisely:** Leverage it for boilerplate, but understand every line
- **Usable solution**: we encourage you to have a simple working solution (even if inefficient) rather than a complex unusable one

**Remember:** This assignment simulates real challenges our engineering team faces daily. We're looking for engineers who can build robust, scalable systems for critical infrastructure.

Good luck! ⚡

---