**No figure (agent_error): the agent ended in an error before it reported usage, so the run wrote no rows. No rule ran.**

It ended with `authentication_failed`: check the key the agent signs in with. On your own machine, start the agent and sign in. In CI, check the secret or the variable that holds the key: GitLab keeps a protected variable from an ordinary branch.
