# Backend mimarisinin düzeltilmesi

Label: wayfinder:map

## Destination

İş kararlarının `domain` ve `application` içinde durduğu, klasöründen ne yaptığı anlaşılan backend için onaylanmış mimari. Kararlar `DECISIONS.md`, ADR, `docs/spec.md`, `docs/design/backend.md` ve `CLAUDE.md` dosyalarına, iş `docs/issues/` altında kodlanmaya hazır ticket'lara yazılır.

## Notes

- **Yalnızca karar üretilir.** Uygulama kodu yazılmaz. Deneme kodu `research/` veya `prototype/` branch'inde kalır; depoda uzak sunucu olmadığı için push edilmez.
- **Kullanıcının kesin seçimleri** (27 Aralık 2026):
  - Ana örnek [wild-workouts](https://github.com/ThreeDotsLabs/wild-workouts-go-ddd-example)'tur. [goapp](https://github.com/bnkamalesh/goapp)'tan yalnızca konuya göre paketleme fikri alınır. [neobank](https://github.com/danielmoisa/neobank) örnek alınmaz, çünkü domain katmanı yoktur.
  - Uygulamanın yazdığı her tablonun `domain`'de bir modeli vardır, tek bir yer kullansa bile. Yalnızca ekrana okunan özetler `domain`'e girmez.
  - Tablolar, HTTP API ve gönderim davranışı değişmez. Bulunan davranış hatası ayrı ticket olur.
  - D38'in "use case transaction görmez, değişikliği tek metotla kaydeder" maddesi yeniden tartışılır.
  - Yeni yapı hiçbir akışa ek sorgu getirmez.
  - Tek transaction, kilit sırası (D55) ve ORM kullanılmaması sabittir.
  - [Senaryo modu](../senaryo/map.md) bu harita bitene kadar bekler.
- **Çalışma biçimi:** Her soruda öneri yazılır, kullanıcının fikri somut senaryoyla çürütülmeye çalışılır.
- **Skill'ler:** Karar ticket'larında `grilling` ve `domain-modeling`; ayrıca `CLAUDE.md` içindeki Backend tablosu.

### Başlangıçtaki tespitler

Yollar `backend/internal/` altındadır, satırlar `2ae1e4e` commit'ine göredir.

- **Use case `postgres` içinde:** `PrepareRecipients` (`prepare.go:29`), `closeAndReact` (`results.go:251`), `closeIfDone` (`settle.go:153`).
- **Kural SQL'de:** tekrarlara her 10 turda bir öncelik (`send.go:34`), 1,05 saniyelik aralık (`send.go:103`), adresin ikinci kampanyada kapanması (`results.go:208`), açık kanalın tanımı (`settle.go:176`; aynısı `CampaignChannel.IsOpen` içinde de var).
- **Eksik model:** `address_blocks`, `customer_consents` ve `channel_state` için domain nesnesi yok. `Delivery` kampanyasını ve kanalını taşımıyor. Provider'ın hata kodları `domain/result.go` içinde.
- **Okunması zor:** `domain` tek düz paket; `Channel` ve `Error`, `id.go` içinde. Bütün store interface'lerini tek `postgres.DB` uyguluyor. Use case'lerin biçimi pakete göre değişiyor.

## Decisions so far

- [Go'da katmanlı mimaride transaction kalıpları](issues/01-transaction-kaliplari.md): saf karar fonksiyonu tek başına yetmiyor; sağlayıcı akışı use case'e taşır, ama kilit sırasını da oraya taşır.
- [Domain'in kavramları ve tablo karşılıkları](issues/02-domain-kavramlari.md): 12 tablonun hepsinin modeli var; `SendChain`, `AddressBlock` ve `AIBudget` yeni nesneler, sayaçlar `CampaignChannel`'ın parçası.
- [SQL'de kalan ve domain'e taşınan kurallar](issues/03-sqldeki-kurallar.md): duraklatma, sonraki iş anı, batch kararı ve kampanya bitişi Go'ya geçer; gerisi SQL'de kalır, sayıları `domain`'den alır.
- [Transaction'ı kimin yönettiği](issues/04-transaction-yonetimi.md): çok nesneli `delivery` akışları transaction provider kullanır, gerisi tek metotla kalır; örnek akışta kesinleşti.
- [Use case'lerin biçimi ve adları](issues/05-use-case-bicimi.md): use case "fiil + nesne" adlı bir metottur ve kendi dosyasındadır; `command`/`query` klasörü ve decorator yoktur, okuma ayrı tiptedir.
- [Klasör ve paket düzeni](issues/06-klasor-duzeni.md): `domain` ve `postgres` tek paket kalır, dosyalar kavrama ve tabloya göre ayrılır; yeni paket açılmaz, import kuralları aynıdır.
- [Yeni yapının bir akışta denenmesi](issues/07-ornek-akis.md): transaction provider kesinleşti; gövde düz fonksiyondur, transaction kilit sırasını ve kapanışı kendisi denetler, sorgu ve süre bugünkü gibidir.
- [Veritabanı ve API'nin ortak JSON biçimi](issues/09-ortak-json.md): API kendi tiplerini kullanır; veritabanı biçimi `domain` etiketlerinde kalır ve tek testle sabitlenir.
- [Kuralların denetimi](issues/10-kurallarin-denetimi.md) (onay bekliyor): tablo-model eşleşmesini ve transaction dışına yazmayı test korur; dosya düzeni incelemeyle korunur.
- [Taşıma sırası ve testlerin yeri](issues/11-tasima-sirasi.md) (onay bekliyor): JSON, modeller, gönderim turu, webhook, hazırlama ve iptal, en son adlar; her adımda sorgu sayısı ölçülür.
- [Kararların belgelere ve ticket'lara yazılması](issues/08-belgeler-ve-ticketlar.md): belgeler güncel; kod işi `docs/issues/` 24-29 arasındadır.

## Not yet specified

Belirsiz konu yok. Harita tamamlandı.

## Out of scope

- Uygulama kodu. `docs/issues/` altındaki ticket'larla yazılır.
- Tablo, HTTP API ve gönderim davranışı değişikliği.
- `web/` ve `mockprovider` kodunun yeniden düzenlenmesi.
