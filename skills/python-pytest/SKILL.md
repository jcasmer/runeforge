---
name: python-pytest
description: Pruebas en Python con pytest - casos parametrizados, fixtures, dobles de prueba para los puertos y casos de error. Úsala al escribir pruebas a partir de criterios de aceptación en proyectos Python.
---

# Pruebas en Python con pytest

## Forma estándar: casos parametrizados
Es el equivalente a las pruebas de tabla de Go.

```python
import pytest

from pagos.domain import Estado, Pago, SinReferencia, conciliar


@pytest.mark.parametrize(
    ("pago", "esperado"),
    [
        pytest.param(Pago(referencia="A1", monto=100), Estado.CONCILIADO, id="pago que coincide"),
        pytest.param(Pago(referencia="A1", monto=90), Estado.PENDIENTE, id="monto distinto"),
    ],
)
def test_conciliar(pago, esperado):
    assert conciliar(pago) == esperado


def test_pago_sin_referencia():
    with pytest.raises(SinReferencia):
        conciliar(Pago(referencia="", monto=100))
```

## Reglas
- El `id` de cada caso dice el criterio que prueba, en el idioma del criterio.
- Cada criterio de aceptación tiene al menos un caso, y los errores esperables tienen el suyo con `pytest.raises`.
- Prueba comportamiento observable, no detalles internos.
- Los casos de uso se prueban con dobles escritos a mano que cumplen el `Protocol` del puerto. Usa `unittest.mock` solo para lo que no puedes reemplazar.
- Fixtures en `conftest.py` cuando se comparten; `tmp_path` para archivos y `monkeypatch` para variables de entorno.
- Una prueba no depende del orden ni del resultado de otra.
- Código async con `pytest-asyncio` o `anyio`, según lo que use el proyecto.

## Escribir pruebas antes de implementar
- La prueba debe fallar por falta del comportamiento, no por un `ImportError` ajeno a la historia.
- Si necesitas una firma para importar, crea la función con `raise NotImplementedError`.
