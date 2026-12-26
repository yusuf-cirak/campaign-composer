# 18: Teslim paketi

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): D24; CLAUDE.md (Teslim edilecekler)

## Ne yapılacak

Projeyi ilk kez gören biri README'yi izleyerek birkaç dakikada çalıştırır ve ne yapıldığını anlar.

## Önce bitmesi gerekenler

- [15: Hazır dashboard ve izler](15-gozlemlenebilirlik.md)
- [16: Eval seti](16-eval.md)
- [17: Arayüzü son haline getirme](17-arayuz-son-kontrol.md)

## Dikkat

- `ai-sessions/` formatı bilinmiyor; önce kullanıcıdan case'in ilgili bölümü istenir.

## Kabul kriterleri

- [ ] Temiz bir kopyada `docker compose up`, `make test` ve `make test-e2e` README'deki haliyle çalışır
- [ ] README kurulum, kısa mimari, örnek istekler, servis adresleri ve bilinen sınırları içerir
- [ ] `DECISIONS.md` ve `docs/adr/` son koda uyar
- [ ] `ai-sessions/` istenen formattadır ve email, yerel yol ve anahtar içermez
- [ ] Git geçmişinde anahtar bulunmaz
