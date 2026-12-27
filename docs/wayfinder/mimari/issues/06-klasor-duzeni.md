# Klasör ve paket düzeni

Type: grilling
Status: resolved
Blocked by: 02, 05

## Question

Paketler nasıl bölünür ve adlandırılır?

- `domain` tek paket mi kalır, konulara mı bölünür? ADR 0012 bölmeyi, `Channel` gibi ortak tipler ek paket istediği için elemişti.
- `application` üç konu paketi olarak kalır mı? `audience` ayrı bir konu olur mu?
- `infrastructure/postgres` tek `DB` tipi olarak mı kalır, dosya adları tabloya mı yoksa use case'e mi göre verilir?
- Paketlerin import kuralları nasıl değişir?

## Answer

Kullanıcı 27 Aralık 2026'da onayladı. Yollar `backend/internal/` altındadır.

**`domain` tek pakettir, her kavram kendi dosyasındadır:**

| Konu | Dosyalar |
|---|---|
| Ortak | `ids.go`, `channel.go`, `errors.go` |
| Kitle | `rule.go`, `catalog.go`, `customer.go`, `consent.go`, `address_block.go` |
| Kampanya | `campaign.go`, `content.go`, `generation.go`, `ai_budget.go` |
| Gönderim | `campaign_channel.go`, `delivery.go`, `turn.go`, `result.go`, `send_chain.go`, `webhook_event.go` |

- **Elenen seçenek, `domain`'i üçe bölmek:** Mümkündür; kümeler arasında döngü yok, ortak tipler kök `domain` paketinde kalabilir. ADR 0012'nin "ek paket gerekir" gerekçesi bu yüzden zayıftır. Asıl neden ad çakışmasıdır: `domain/campaign` ile `application/campaign`, `domain/delivery` ile `application/delivery` aynı paket adını taşırdı. Bedeli, konular arasındaki yanlış bağı derleyicinin yakalamamasıdır.
- **Ölçüm** (`2ae1e4e`): `domain` 11 dosya, 2.090 satır. `domain.X` kullanımı 84 dosyada 1.793 yerde geçer.

**`application`:** `composer`, `campaign` ve `delivery` kalır. `audience` paketi açılmaz, çünkü kitlenin kendi use case'i yoktur.

**`infrastructure/postgres` tek pakettir, dosyalar tabloya göre adlandırılır:**

| Bugün | Yeni dosyalar |
|---|---|
| `send.go`, `settle.go`, `results.go`, `prepare.go` | `campaign_channels.go`, `deliveries.go`, `channel_state.go`, `address_blocks.go`, `customer_consents.go`, `webhook_events.go` |
| `generations.go` | `ai_calls.go`, `ai_budget.go` |
| `audience.go` | `rule_sql.go` |
| `views.go` | `campaign_views.go` |
| `db.go` | `db.go`, `transaction.go` |

- Birden çok tabloyu okuyan sorgu, asıl seçtiği veya yazdığı tablonun dosyasındadır.
- Pakette iki tip vardır: `DB` bağlantı havuzunu tutar (okumalar, tek metotla kaydedilenler), `transaction` yalnızca açık transaction'ı tutar (`Transact` içindeki adımlar).
- **Koşul:** Bu tablo transaction provider'a bağlıdır. Örnek akışta provider seçilmezse akışlar `postgres`'te kalır ve dosya adları yeniden sorulur.

**Import kuralları** (`test/architecture_test.go`) değişmez. Provider kodlarını çeviren interface'i `delivery` tanımlar, `cmd` bağlar.

**Ad:** `Monitor.Run`, `MonitorBacklog` olur (`monitor_backlog.go`).
