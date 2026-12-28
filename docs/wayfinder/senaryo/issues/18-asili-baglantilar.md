# Öldürülen servise asılı kalan bağlantılar

Type: research
Status: resolved

## Question

Postgres, Valkey, `api` veya provider gerçekten yokken ona açılan bağlantı ne kadar asılı kalır ve verilen sözleri bozar mı?

- Öldürülen container'a yeni bağlantı reddedilmiyor, asılı kalıyor ("Container'ı Docker içinden öldürüp geri açma").
- Bugünkü sınırlar: Postgres'te 5 saniye (`postgres/db.go`), provider'da istek başına toplam 10 saniye (`provider/client.go`). Valkey istemcisinde ve nginx'te açıkça yazılmış bir bağlanma sınırı bulunamadı; kütüphanenin varsayılanı doğrulanır.
- Denetlenecek sözler: Valkey veya `api` yokken gönderim hiç durmaz. Postgres dönünce en geç 2,5 dakikada, provider dönünce en geç 90 saniyede gönderim sürer.
- Uygulamanın kendi worker'ı ve gerçek container'larla, 30 saniye ve 5 dakikalık kesintilerle ölçülür.

## Answer

28 Aralık 2026'da uygulamanın kendi container'larıyla ölçüldü. Rapor: `research/hanging-connections` dalı, `docs/wayfinder/senaryo/research/asili-baglantilar.md`.

- **Valkey veya `api` yokken gönderim durmaz:** Tutuyor. En uzun ara Valkey'de 3,2 saniye (7 kesinti), `api`'da 1,1 saniye (5 kesinti).
- **Postgres dönünce en geç 2,5 dakika:** Tutuyor. 8 kesintide en uzunu 6,3 saniye.
- **Provider dönünce en geç 90 saniye:** Kanıtlanmadı. Yalnızca 20 saniyelik tek kesinti ölçüldü (3,1 saniye). Uzun kesintide hesap yaklaşık 88 saniyedir, pay 2 saniye.
- **Bağlantı sınırları:** Valkey istemcisi 5 saniye, nginx 60 saniye; ikisi de kütüphanenin varsayılanıdır.
- **"Ulaşılamama" kararı değişmez:** Asılı kalan ve reddedilen bağlantının ikisi de "gitmedi" sayılır. Farkı, asılı bağlantının 10 saniyeye kadar beklemesidir.
- **Ölçülmeyen:** 30 saniyelik ve 5 dakikalık provider kesintisi, birleşik arızalar, Mac ve Linux.

Kalan soru: [Provider dönüşünde 90 saniye sözü](20-provider-90-saniye.md).
