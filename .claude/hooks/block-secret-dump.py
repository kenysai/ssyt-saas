#!/usr/bin/env python3
"""PreToolUse hook for Bash: refuse commands that print the whole environment or a .env file.

Why: `export $(grep ... .env)` prints every variable (API keys included) when the grep finds nothing,
because a bare `export` lists the environment. The same happens with env, printenv, set and declare -x.
Exit code 2 blocks the command and shows the message to the model."""
import json
import re
import sys

try:
    command = json.load(sys.stdin).get("tool_input", {}).get("command", "")
except Exception:
    sys.exit(0)

# split into simple commands on ; && || | newline and the start of $( ( `
segments = re.split(r"[;&|\n]+|\$\(|\(|`", command)
DUMP = re.compile(r"^\s*(?:sudo\s+)?(?:env|printenv|set|export(?:\s+-p)?|declare\s+-[xp]+|typeset\s+-[xp]+|compgen\s+-e)\s*$")
READ_ENV_FILE = re.compile(r"^\s*(?:cat|head|tail|less|more|bat|sed|awk|cut|nl|tac|xxd|od|strings)\b[^#]*?(?:^|[\s/=\"'])\.env(?:\.[\w.-]+)?(?:[\s\"']|$)")

reason = None
if re.search(r"\bexport\s+\$\(|\bexport\s+`", command):
    reason = ("`export $(...)` prints the whole environment when the substitution is empty. "
              "Use: while IFS= read -r l; do export \"$l\"; done < <(grep -E '^NAME=' file)")
else:
    for seg in segments:
        if DUMP.match(seg):
            reason = "this command prints the whole environment, which holds API keys"
            break
        if READ_ENV_FILE.match(seg) and ".env.example" not in seg:
            reason = "this command prints a .env file, which holds secrets"
            break

if reason:
    sys.stderr.write("Blocked: " + reason + ". Never print the environment or .env; read one named variable, or test with [ -n \"$NAME\" ].\n")
    sys.exit(2)
