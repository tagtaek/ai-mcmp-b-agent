import json
from pathlib import Path

import pytest


FIXTURES = Path(__file__).parents[1] / "fixtures"


@pytest.fixture
def candidates():
    return json.loads((FIXTURES / "candidates.json").read_text(encoding="utf-8"))


@pytest.fixture
def monitoring():
    return json.loads((FIXTURES / "monitoring_normal.json").read_text(encoding="utf-8"))


@pytest.fixture
def current():
    return json.loads((FIXTURES / "current_deployment.json").read_text(encoding="utf-8"))

