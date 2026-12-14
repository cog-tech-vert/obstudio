"""Deterministic checks for the otel-instrument AGENTS.md handoff guidance."""

import json
from pathlib import Path


REPO_ROOT = Path(__file__).resolve().parent.parent
INSTRUMENT = REPO_ROOT / "skills" / "otel-instrument" / "SKILL.md"
PLUGIN_INSTRUMENT = REPO_ROOT / "plugins" / "obstudio" / "skills" / "otel-instrument" / "SKILL.md"
KVSTORE_RUBRIC = REPO_ROOT / "evals" / "go" / "kvstore" / "eval" / "qual" / "instrument.json"
BEGIN = "<!-- otel-instrument:begin -->"
END = "<!-- otel-instrument:end -->"


def _squash(text: str) -> str:
    return " ".join(text.split())


def _section(text: str) -> str:
    start = text.index("#### Agent Instructions For Future Iterations")
    return text[start:text.index("\n## Scope\n", start)]


def test_instrument_records_agent_instructions_after_the_gate():
    section = _squash(_section(INSTRUMENT.read_text()))
    for term in (
        "After implementation passes the compile/type/import gate",
        "`AGENTS.md` at the instrumented service root",
        BEGIN,
        END,
        "replace that block in place; never append a second copy",
        "Preserve every byte outside the block",
        "`$otel-instrument` Fast Path",
        "run `$otel-audit` first",
        "Never write credentials",
    ):
        assert term in section, term


def test_instrument_leaves_host_specific_instruction_files_alone():
    section = _squash(_section(INSTRUMENT.read_text()))
    assert "Do not create or edit `CLAUDE.md`, `.github/copilot-instructions.md`, `.cursor/rules/`" in section
    assert "list any that exist in the report as not updated" in section


def test_instrument_reports_or_skips_agent_instructions():
    text = INSTRUMENT.read_text()
    finalize = _squash(text[text.index("### 7. Finalize"):text.index("#### Agent Instructions For Future Iterations")])
    assert "Apply **Agent Instructions For Future Iterations** below" in finalize
    section = _squash(_section(text))
    assert "Skip this step when the user declines agent-instruction changes, the run is audit-only" in section
    assert "do not add an ID or `changes` record" in section


def test_plugin_copy_matches_canonical_instrument_skill():
    assert PLUGIN_INSTRUMENT.read_text() == INSTRUMENT.read_text()


def test_kvstore_rubric_checks_the_agents_md_block():
    rubric = json.loads(KVSTORE_RUBRIC.read_text())
    assert rubric["skill"] == "otel-instrument"
    matches = [item for item in rubric["rubric"] if BEGIN in item and END in item]
    assert len(matches) == 1
    assert "./service/AGENTS.md" in matches[0]
    assert "CLAUDE.md" in matches[0]
