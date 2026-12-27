# Clean architecture, katmanlar önce gelir

Kod önce dört modüllü bir modular monolith olarak planlandı. Uygulama büyük olmadığı için vazgeçildi; tek projede dört katmanlı clean architecture kullanılır.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D38.

## Elenen seçenekler

- Modular monolith (ilk karar): her modüle ayrı şema, ayrı migration, `contracts` paketi ve sınır testi gerekir. `delivery` alıcıları doğrudan sorgulayamaz, `audience` üzerinden sayfa sayfa alır. Bu ölçekte bedeli faydasından büyüktür.
- Mikroservisler: ağ hataları ve dağıtık işlemler getirir, bu ölçekte faydası yoktur.

- Alan önce, katman sonra (`delivery/{domain,application,…}`): modular monolith'e geri döner. Webhook işleme üç alanın aynı transaction'ı paylaşmasını gerektirir.
- Bütün use case'ler tek pakette: yaklaşık 20 use case ve bütün interface'ler tek ad alanında birikir.
- `domain`'i alanlara bölmek: `domain/campaign` ile `application/campaign` gibi aynı adlı paketler oluşur.
- Tablo başına repository: webhook beş repository'yi elle sıraya koyar, kilit sırası her use case'te yeniden hatırlanır, son kontrol tek sorgu olamaz.
- Transaction'ı `context` içinde taşımak: yanlış `ctx` verilirse yazma hata vermeden transaction dışında kalır.
- EF Core benzeri kütüphaneler (26 Aralık 2026'da bakıldı, denenmedi):
  - [ant](https://github.com/skudra-go/ant): `SaveChanges` vardır, ama 8 haftalıktır (v0.11.1). `database/sql` ister; River'ın [ana sürücüsü pgx'tir](https://riverqueue.com/docs/database-drivers). Yükümüz toplu SQL olduğu için değişiklik takibinin faydası azdır.
  - [sorm](https://github.com/dvislobokov/sorm): tek geliştiricisi vardır, kullanımı görünmüyor.
- `depguard` linter kuralı: `make test` yalnızca Docker ister; linter çalıştırılmazsa kural sessizce devre dışı kalır.

## Repo kökü

Go kodu ilk başta köktedi ve `web/`, `docs/`, `deploy/` ile yan yana duruyordu. 27 Aralık 2026'da `backend/` altına taşındı. İçerideki `cmd/` ve `internal/` düzeni [Go'nun sunucu projeleri için önerisidir](https://go.dev/doc/modules/layout). Modül adı değişmediği için import'lar aynı kaldı.

Elenenler:

- `go.mod`'u kökte bırakmak: Go'nun [en basit dediği yoldur](https://go.dev/doc/modules/managing-source), ama gerekçesi modül yayımlamaktır. Biz modül yayımlamıyoruz, kök ise iki uygulamanın dosyalarını karıştırıyordu.
- `apps/backend` ve `apps/web`: `packages/` klasörümüz olmadığı için yalnızca yolları uzatır.
- `apps/api`, `apps/worker`, `apps/mock-provider`: üç program aynı `internal/` kodunu kullanır, klasörlerde yalnızca birer `main.go` kalırdı.
- API örneklerini kökte ortak bir `contract/` klasörüne almak: Go'nun test önbelleği modül dışındaki dosyayı izlemez. Denendi: dışarıdaki dosya bozulunca test `ok (cached)` dedi, modül içindeki dosya bozulunca kaldı.

## Transaction'ı kim yönetir

İlk kararda use case transaction görmüyordu. Tur sonucu ve webhook'ta kararın ardından sayaç, kampanya ve River işi de değiştiği için adımlar `postgres`'e yığıldı. 27 Aralık 2026'da çok nesneli `delivery` akışları callback'e (`Transact`) geçti.

- Callback ilk seferinde "içeride yanlışlıkla dıştaki store kullanılabilir" diye elenmişti. Bunu artık gövdenin düz fonksiyon olması ve bir test önler.
- Yalnızca saf karar fonksiyonu: karardan sonra yazılan nesneleri use case'e taşımaz.
- Her akışa callback: tek adımda kaydedilen değişikliklere yalnızca kod ekler.
- Use case başına ayrı tip ve decorator ([wild-workouts](https://github.com/ThreeDotsLabs/wild-workouts-go-ddd-example)): decorator komutun tamamını loglar, bizde `prompt` loga yazılırdı.
- **Deneme:** Tur sonucunun sorgu sayısı yedi durumda da aynı kaldı (11-14). p50 5,46-5,98 ms yerine 5,44-5,88 ms, p90 6,84-7,04 ms yerine 7,09-7,28 ms sürdü.

## Bedeli

`domain` içindeki alanların birbirine bağlanmasını derleyici engellemez; katmanların yönünü test denetler. Callback'te kilit sırası use case'ten bozulabilir; transaction bunu derlemede değil, çalışırken reddeder. Bir parçayı sonradan ayrı servise çıkarmak daha çok iş ister.
