# Frontend tasarımı

Label: wayfinder:map

## Destination

Onaylanmış ekranlar, kütüphaneler ve yaklaşım; `web/` altında sahte API yanıtlarıyla çalışan prototip; her ekranın backend'den istediği veriyi yazan `docs/design/frontend.md`.

## Notes

- **Harita uygulamayı da kapsar:** Wayfinder normalde yalnızca karar üretir. Burada kalıcı prototip de haritanın içindedir.
- **Prototip iki aşamalıdır:** Önce atılabilir taslaklar, seçimden sonra `web/` altında kalıcı kod. Kalıcı kodda yalnızca API yanıtları sahtedir; backend gelince ekran kodu değişmez.
- **Kesin olanlar:** React, TypeScript, Vite, TanStack Router ve Query, shadcn. Başka her kütüphanenin nedeni yazılır.
- **Ekran yapısı:** D46. Elenen template'ler: [ADR 0018](../../adr/0018-hazir-template-kullanilmaz.md).
- **Prototipte görünecekler:** mutlu yolun yanında hata, bekleme, durdurulan gönderim, sonuç bekleyenler ve kapalı adresler.
- **`docs/design/frontend.md`** ilk ekran kararıyla açılır ve her kararla büyür. Yalnızca ekranın istediği veriyi ve spec'teki eksikleri tutar. API'nin tek kaynağı `docs/spec.md`'dir; karara bağlanan eksik oraya işlenir.
- **Çalışma biçimi:** Her soruda öneri yazılır. Kullanıcının fikri somut senaryoyla çürütülmeye çalışılır.
- **Skill'ler:** `CLAUDE.md` içindeki Frontend tablosu. Karar ticket'larında `grilling` ve `domain-modeling`, taslaklarda `prototype`.

## Decisions so far

- [Ekranların durumları ve akışı](issues/01-ekran-durumlari.md): içerik hatası kartta kalır, anahtarlar AI çağırmaz, üretim sürerken arayüz bekler, geri dönüşü zor işlemler onay ister (D48).
- [Görsel yön ve tema](issues/02-gorsel-yon.md): "Sayım" yönü, yalnızca açık tema, Geologica; her durum şekil, desen ve yazıyla ayrılır, her rengin tek anlamı vardır (D49).
- [Spec'te ekranın ihtiyaç duyduğu eksikler](issues/03-spec-eksikleri.md): test modu yalnızca örnekleri yanıtlar, örnekler `GET /api/meta` ile gelir, kampanyanın adı yoktur, farklı kişi sayısı sabit hedef olarak gösterilir (D3, D37, D46).
- [SSE istemcisi ve sahte akış araştırması](issues/04-sse-arastirmasi.md): `EventSource` yeterli, ama kalıcı kapanma, sayfa yenileme ve 6 bağlantı sınırı bizim çözmemizi ister; MSW sahte akışı destekler, `Last-Event-ID` denemesi yapamaz.
- [Hazırlık görünümü](issues/05-hazirlik-taslaklari.md): istek ekranı, kitle ve metinlerin sırayla dolduğu canlı yazım, ardından Kitle, Mesajlar, Kontrol adımları; talimat alanı **Düzenleme iste** ile açılır (D50).
- [Canlı takip görünümü](issues/06-takip-taslaklari.md): her kanalın kendi kartı vardır; durum, karar kutusu, çubuk ve yedi sayı aynı karttadır, telefonda kartlar alt alta durur ve üstte iki kanalın durumunu gösteren satır kalır (D51).
- [Canlı veri yaklaşımı](issues/07-canli-veri.md): her bağlantı tam durumla açılır, durum Query cache'inde ve taslak ekranın kendi state'inde durur, kopunca ekran yeniden bağlanır, gizli sekme bağlantısını kapatır (D52).
- [Kütüphaneler, form ve state](issues/08-kutuphaneler.md): shadcn ve Base UI, Zod, MSW, tarayıcıda Vitest; form, grafik, hareket ve state kütüphanesi yok; dış shadcn parçaları yalnızca şartlarla kopyalanır (D53).
- [Web iskeleti ve sahte API](issues/09-iskelet-ve-sahte-api.md): `web/` açılır, API yanıtının alanları spec §8'dedir, canlı bağlantı ve 26 senaryo çalışır, testler container'da geçer.
- [Ana sayfa ve canlı yazım](issues/10-ana-sayfa-ve-canli-yazim.md): İstek yazma, geçmiş, canlı yazım, koşul onayı, ret ve hata ekranları çalışır; taslak olayına `replay` alanı eklendi.
- [Hazırlık adımları ve başlatma](issues/11-hazirlik-adimlari.md): Kitle, Mesajlar ve Kontrol adımları, elle düzeltme, talimat, 409 seçimi ve başlatma onayı çalışır; neden kodları spec §8'e yazıldı.
- [Canlı takip ekranı](issues/12-takip-ekrani.md): sayılar, nedenler, geri sayımlar, **Durdur**, **Devam et** ve **Bitir** çalışır; neden kodları ve `server_time` kuralı spec §8'e yazıldı.
- [Prototipin son kontrolü](issues/13-son-kontrol.md): klavye odağı, en kötü veri, azaltılmış hareket ve kaydedilmemiş metin düzeltildi, kullanılmayan alanlar silindi; kullanıcının ekran onayı bekleniyor.

## Not yet specified

Yok. Kalıcı prototip 09-13 numaralı ticket'lara bölündü: [iskelet ve sahte API](issues/09-iskelet-ve-sahte-api.md), [ana sayfa ve canlı yazım](issues/10-ana-sayfa-ve-canli-yazim.md), [hazırlık adımları](issues/11-hazirlik-adimlari.md), [takip ekranı](issues/12-takip-ekrani.md), [son kontrol](issues/13-son-kontrol.md).

## Out of scope

- Backend tasarımı ve kodu. `frontend.md` bittikten sonra ayrı bir çalışmada yapılır.
