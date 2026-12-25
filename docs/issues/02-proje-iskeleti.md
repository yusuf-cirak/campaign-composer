# 02: Proje iskeleti tek komutla açılır

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §2, §8, §12; D15, D31, D32, D34, D37, D38, D41

## Ne yapılacak

`docker compose up` bütün servisleri açar. Tarayıcıda çalışma modunu gösteren boş bir sayfa görünür. `make test` çalışır ve arkasında container bırakmaz.

## Önce bitmesi gerekenler

Yok, hemen başlanabilir.

## Dikkat

- Dört modül yalnızca iskelet olarak kurulur; iş kuralı içermez.
- Her modülün kendi Postgres şeması ve migration'ları olur.
- SQL sınırını derleyici göremediği için sınır testi başka modülün şema adını içeren sorguları da arar.

## Kabul kriterleri

- [ ] Temiz kopyada tek komutla bütün servisler sağlıklı duruma gelir
- [ ] `api` ve iki `worker` aynı anda açılınca migration bir kez çalışır
- [ ] `/livez` DB kapalıyken 200, `/readyz` DB kapalıyken 503 döner
- [ ] River kendi şemasında kurulur; örnek bir iş, transaction geri alınınca çalışmaz, kaydedilince çalışır
- [ ] Valkey `kill -9` sonrası açılınca 1 saniyeden eski veriyi korur
- [ ] Valkey kapalıyken `/readyz` 200 döner ve servisler çalışmaya devam eder
- [ ] `AI_API_KEY` yokken sayfada test modu, varken canlı mod rozeti görünür; key hiçbir yanıtta yer almaz
- [ ] Bilerek eklenen yasak import ve başka şemaya giden SQL sınır testini düşürür
- [ ] `make test` sonrasında, testler yarıda kesilse bile, testin açtığı container, ağ ve volume kalmaz
- [ ] `.env` git'e girmez, `.env.example` bütün ayarları açıklar
