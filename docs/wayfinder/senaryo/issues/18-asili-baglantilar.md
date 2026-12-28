# Öldürülen servise asılı kalan bağlantılar

Type: research
Status: claimed

## Question

Postgres, Valkey, `api` veya provider gerçekten yokken ona açılan bağlantı ne kadar asılı kalır ve verilen sözleri bozar mı?

- Öldürülen container'a yeni bağlantı reddedilmiyor, asılı kalıyor ("Container'ı Docker içinden öldürüp geri açma").
- Bugünkü sınırlar: Postgres'te 5 saniye (`postgres/db.go`), provider'da istek başına toplam 10 saniye (`provider/client.go`). Valkey istemcisinde ve nginx'te açıkça yazılmış bir bağlanma sınırı bulunamadı; kütüphanenin varsayılanı doğrulanır.
- Denetlenecek sözler: Valkey veya `api` yokken gönderim hiç durmaz. Postgres dönünce en geç 2,5 dakikada, provider dönünce en geç 90 saniyede gönderim sürer.
- Uygulamanın kendi worker'ı ve gerçek container'larla, 30 saniye ve 5 dakikalık kesintilerle ölçülür.
