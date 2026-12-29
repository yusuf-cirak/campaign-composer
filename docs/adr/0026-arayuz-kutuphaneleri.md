# Arayüz az kütüphane kullanır

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D53. Boyutlar 26 Aralık 2026'da esbuild ile ölçüldü (minify ve gzip sonrası, React hariç).

## Elenen kütüphaneler

- **Vue.js:** Case sayfasında yazar, başvuru e-postası seçimi serbest bırakır. Kullandığımız shadcn ve Base UI, React içindir. Vue ile bu bileşenlerin yerine başka bir set gerekirdi.
- **Radix tabanı:** shadcn Temmuz 2026'dan beri [yeni projelerde Base UI kurar](https://ui.shadcn.com/docs/changelog/2026-07-base-ui-default). Radix desteklenir, ama sıfırdan başlayan projede üstünlüğü yoktur.
- **TanStack Form (16,6 KB), React Hook Form (13,3 KB):** Çok alanlı formlarda değer katar. Bizdeki zorluk, canlı güncelleme gelirken yazılan metni korumaktır.
- **OpenAPI'den tip üretmek:** Backend'in şema üretmesi gerekir, bu seçilmedi. `openapi-typescript` 7.13.0, TypeScript 7'yi desteklemez (`^5.x` ister).
- **Valibot (1,9 KB):** Zod'dan (27 KB) küçüktür, ama daha az yaygındır.
- **Recharts (116 KB), Motion (57 KB):** Tek grafiğimiz düz HTML çubuk, hareketler CSS geçişidir.
- **Kendi sahte Node sunucumuz:** Bağlantı davranışı gerçek olurdu, ama ikinci bir backend'e bakmak gerekirdi.
- **Playwright ile gerçek tarayıcı (önceki karar):** Kullanıcı test bağımlılığını Docker ile sınırladı ve Playwright istemedi. Bedeli yerleşim testleridir: jsdom sayfayı çizmez.
  - Ölçüldü (27 Aralık 2026, projenin kopyasında, MSW 3.0.13, `eventsource` paketi ve geçici bir uyarlama katmanıyla): 207 testin 147'si jsdom'da geçti. Canlı bağlantının dokuz testi de geçti; önceki "MSW'nin SSE desteği tarayıcı ister" gerekçesi yanlıştı.
  - Taşma ölçen testler jsdom'da boşuna geçer, çünkü bütün ölçüler 0'dır. Bu yüzden 147 sayısı korunan davranışı olduğundan fazla gösterir.
  - Düşen 60 testin çoğu, uyarlama katmanında olmayan `toBeInViewport` ve `toMatchTextContent` yüzünden düştü. Birkaçının nedeni incelenmedi. MSW, kapanan bağlantıda iki yakalanmamış hata verdi; taşırken çözülmelidir.

## İncelenen shadcn kayıtları

Kodları okundu, çalıştırılmadı. Üçü de MIT lisanslıdır (OrbUI'ın yalnızca ücretsiz bölümü).

- **[affectUI](https://github.com/flohoeller/affectui):** Parçaları tek dosyadır ve paket istemez. Renkler kodun içine yazılıdır, bizim temamızı kullanmaz. `email-draft` (803 satır) alıcı ve üslup değiştirme gibi bizde olmayan işlere göredir. Email kartı için görsel referanstır.
- **[beUI](https://github.com/starc007/ui-components):** `streaming-response` metni akıtmaz; kopyala, beğen ve kaynak düğmeleri ekler, yaklaşık 3.000 satır kod ve Motion getirir. `prompt-input` yaklaşık 5.800 satırdır. Motion istemeyen `text-shimmer` shadcn'de hazır vardır.
- **[OrbUI](https://github.com/designeraashish/orbui):** Ses küreleri, AI yüzleri ve arka planlar içerir, Motion ister. D49'a göre hareket yalnızca bir değişikliği anlatır.

shadcn'in kendi [`shimmer`](https://ui.shadcn.com/docs/utils/shimmer) efekti ve `Marker` bileşeni "SMS yazılıyor" göstergesini ek paket olmadan karşılar. Azaltılmış hareketi kendisi destekler.
