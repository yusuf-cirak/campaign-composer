# 34: Koşu yöneticisi ve ilk koşu

Status: done

**Kaynak:** D63, D64, D65, D67; spec §14; [ADR 0036](../adr/0036-senaryo-modu.md)

## Ne yapılacak

`runner` servisi arızasız bir koşuyu baştan sona yürütür: kampanyasını sahte AI ile açar, gönderir, kaydeder ve canlı akışla bildirir. Henüz söz denetlenmez.

## Önce bitmesi gerekenler

- [32](32-docker-kapisi.md)
- [33](33-provider-ariza-plani.md)

## Dikkat

- `worker` koşunun metnini tanır ve sahte AI'a yollar; aynı süreçte iki AI istemcisinin çalışması denenmedi, önce bu denenir.
- `runner` tarayıcının kimliğini (cookie) kaydetmez ve loglamaz.
- `Origin` ile `Host`'un aynı olması yetmez; `Host` listede olmalıdır (DNS rebinding).
- `/api/scenario/` nginx'te `/api/`'den ayrılır, `events` için buffering kapanır.
- Yarım yazılmış son satır okunurken atlanır.

## Kabul kriterleri

- [x] Koşunun kampanyası 3.000 SMS ve 5.000 email ile tamamlanır ve koşuyu başlatanın listesinde görünür
- [x] Canlı modda da koşu gerçek AI'a istek yollamaz, bütçeden para ayırmaz; gerçek anahtar sahte AI'a gitmez
- [x] Koşunun metni `GET /api/meta` yanıtında yoktur, test modunda kabul edilir
- [x] Diğer kampanyaların AI yolu değişmez (test ve canlı mod)
- [x] Yabancı `Origin` ve yabancı `Host` reddedilir
- [x] Süren kampanya veya koşu varken başlatma 409 döner ve nedenini yazar; sonuç bekleyen tamamlanmış kampanya engel olmaz
- [x] Aynı kimlikle gelen ikinci istek ikinci koşu açmaz
- [x] Kampanya açma, başlatma, plan yollama ve iptal adımlarında "yapılacak" yazılıp ölen `runner` işi bir kez yapar ve koşuyu bitirir
- [x] Durdurma planı siler, servisleri açar, kampanyayı iptal eder
- [x] Akış her bağlantıda tam durumla başlar; `api`, Valkey veya Postgres yokken kesilmez
- [x] Son 100 koşu saklanır; dosyada telefon, email, isim ve cookie değeri bulunmaz

## Sonuç

- İki AI istemcisi aynı süreçte çalışıyor (`TestScenarioAI*`).
- Sahte AI `runner`'ın içindedir: AI yazarken ölen `runner` üretimi de düşürür. Yeniden açılan `runner` bunu normal API'nin **Tekrar dene** adımıyla düzeltir ve olaylara yazar.
