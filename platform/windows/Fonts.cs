using System.Globalization;
using System.Text.Json;
using System.Windows.Markup;
using System.Windows.Media;

namespace Aint;

public partial class MainWindow
{
    // WPF 字体字符串也能表示文件和 URI。只接受单一的本机字体族名称。
    private static bool LocalFamily(string name) =>
        !string.IsNullOrWhiteSpace(name) && name.Length <= 128 &&
        name.IndexOfAny(['/', '\\', '#', ':', ',', '?', '%']) < 0 && !name.Any(char.IsControl);

    private static string SystemFontsJson()
    {
        var language = XmlLanguage.GetLanguage(CultureInfo.CurrentUICulture.IetfLanguageTag);
        var families = Fonts.SystemFontFamilies
            .Where(f => LocalFamily(f.Source))
            .DistinctBy(f => f.Source, StringComparer.OrdinalIgnoreCase)
            .Select(f => new { name = f.Source, label = f.FamilyNames.TryGetValue(language, out var n) ? n : f.Source })
            .OrderBy(f => f.label, StringComparer.CurrentCultureIgnoreCase);
        return JsonSerializer.Serialize(families);
    }

    private void SetCaptionFont(string name)
    {
        if (LocalFamily(name))
            CaptionTitle.FontFamily = new FontFamily(name + ", " + FontFamily.Source);
        else
            CaptionTitle.ClearValue(FontFamilyProperty);
    }
}
