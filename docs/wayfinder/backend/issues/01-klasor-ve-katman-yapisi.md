# Clean architecture'ın klasör ve katman yapısı

Type: grilling
Status: resolved

## Question

Clean architecture seçildi. Go'da hangi klasörlerle kurulur ve bağımlılıklar hangi yöne gider?

- 2-3 klasör düzeni; her biri kampanya oluşturma, 100 kişilik gönderim ve webhook işleme akışlarında gösterilir, biri önerilir.
- Use case'ler iş alanına göre ayrı paketlerde mi, tek pakette mi durur? Webhook işleme aynı transaction'da gönderim, sayaç, izin, kapalı adres ve kampanyaya yazar; düzen bunu bölmemelidir.
- Interface'leri kullanan taraf tanımlar. Hangileri gereklidir, ne kadar küçük olur? Use case Postgres'i import edemediği için repository interface'i kaçınılmazdır; tablo başına mı, use case başına mı yazılır?
- Transaction'ı use case başlatır. pgx tipi iç katmana sızmadan nasıl taşınır, River işi aynı transaction'a nasıl eklenir?
- `cmd/api`, `cmd/worker` ve `cmd/mock-provider` neyi paylaşır?
- Bağımlılık yönünü ne denetler: linter kuralı mı, test mi?

Sonuç D38'i, ADR 0012'yi ve `CLAUDE.md` Mimari bölümünü günceller.

## Answer

Kod düzeni: [design/backend.md](../../../design/backend.md). Karar: D38. Elenen düzenler: [ADR 0012](../../../adr/0012-modular-monolith.md).

- **Düzen:** `domain`, `application/{composer,campaign,delivery}`, `infrastructure`, `presentation`. Bağımlılık içe doğrudur. Webhook işleme bütünüyle `delivery` içindedir ve tek transaction'dır.
- **`domain`** tek pakettir.
- **Interface'ler** use case başına, kullanan pakette yazılır.
- **Transaction:** Use case açmaz ve görmez. Değişikliğin tamamını `SaveTurn` gibi tek metoda verir; transaction ve River işi `infrastructure/postgres` içindedir. ORM kullanılmaz.
- **Programlar:** `api` ve `worker` aynı katmanları paylaşır. `mock-provider` ayrı programdır. İstek ve imza kodunu provider istemcisiyle paylaşması kararı sonra değişti ([Webhook ve mock provider sözleşmesi](09-webhook-ve-mock-provider.md)).
- **Denetim:** `make test` içindeki Go testi, linter değil.
- **Denenmedi:** Bitirme çağrısının yalnızca iş ID'siyle çalışması `JobCompleteTx` kaynağından okundu.
