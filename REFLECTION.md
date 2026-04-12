Reflection Report: AxoFlow
Career Goal: My goal is to become a backend or systems software engineer, focusing on building high-performance developer tools and automation workflows.

Activity Description
For this assignment, a partner and I developed AxoFlow, a terminal-native (TUI) orchestration layer designed to manage various AI coding agents. We noticed that using multiple tools like Cursor CLI or Claude Code often felt fragmented, so we built AxoFlow to serve as a "control center". The project handles everything from repository scanning and framework detection to generating multi-step execution plans that are then routed to specific AI adapters.

Technical Decisions
We made several specific architectural choices to ensure the tool was both fast and extensible:

Language Choice: We chose Go because of its excellent concurrency primitives and its ability to compile into a single, small binary, which is ideal for CLI tools.

Interface: Rather than a basic text-in/text-out CLI, we used the Bubble Tea framework. This allowed us to build a responsive, stateful terminal UI that feels like a modern application.

Persistence: We integrated SQLite via a local database to track "runs" and "plans". This ensures that even if a user closes their terminal, their agent's progress and event logs are saved and can be replayed later.

Modular Design: We implemented an Adapter pattern for the agent routing. This makes it easy for other developers to add support for new AI models or CLI tools by just implementing a simple interface.

Contributions
This was a collaborative effort between me and one other student. My primary responsibilities included:

TUI Interaction Model: I designed the core UI loop using Bubble Tea, specifically handling how the user cycles focus between different panels using the Tab key and managing global keybindings.

Core CLI Commands: I implemented the logic for the axoflow init and axoflow doctor commands. These are critical for verifying that a user's environment has the necessary dependencies and that the local SQLite database is properly initialized.

Documentation & Guidelines: I wrote the initial CONTRIBUTING.md and README.md to define the project structure and ensure our development workflow remained consistent.

Quality Assessment
Overall, I’m very happy with how AxoFlow turned out. The TUI is snappy and provides a much better overview of agent activity than a standard scrolling terminal.

What went well: The local-first approach with SQLite works perfectly for tracking long-running tasks without needing a cloud backend.

Future Improvements: Our current plan generation is somewhat deterministic. If I were to redo this, I would prioritize the Ollama integration earlier in the development cycle to allow for truly local, LLM-powered planning that doesn't rely on external API keys.

Technical Debt: We still need to refine the streaming output rendering in the TUI to prevent occasional flickering during large data transfers.