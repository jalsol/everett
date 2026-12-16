# Scenario exploration

A campaign starts by running the fixture to its first decision boundary.
Each subsequent run follows a recorded prefix and tries a legal next action.
The controller checks the child's prefix before keeping its observed behavior.
The campaign seed belongs to the host policy. The simulation seed is passed
independently to each GoSim run.

The run limit counts all attempted worker runs, including frontier discovery
and unsuccessful attempts. The depth limit counts coordination decisions.
The wall-time limit applies to the campaign loop and is also passed to its
worker requests. The native driver starts closing the worker when a request
reaches its deadline. Process cleanup can extend the measured elapsed time.

A bound leaves an explicit list of untried choices. An interrupted request
returns its choice to that list. Exhaustion of the supported frontier is
reported only after every remaining choice was visited and all prefixes passed
verification.
