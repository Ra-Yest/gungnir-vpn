import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/confirm_sheet.dart';
import 'package:gungnir_vpn/ui/screens/servers/servers_screen.dart';
import 'package:gungnir_vpn/ui/screens/servers/server_list_card.dart';

void main() {
  testWidgets('manual VLESS add, invalid link, favorite and delete',
      (WidgetTester tester) async {
    tester.view.physicalSize = const Size(800, 900);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final SimEngineClient sim = SimEngineClient();
    addTearDown(sim.dispose);
    await tester.pumpWidget(ProviderScope(
        overrides: [engineClientProvider.overrideWithValue(sim)],
        child: MaterialApp(
            theme: AppTheme.dark(),
            locale: const Locale('ru'),
            supportedLocales: AppLocalizations.supportedLocales,
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            home: const Scaffold(body: ServersScreen()))));
    await tester.pumpAndSettle();
    final ProviderContainer container =
        ProviderScope.containerOf(tester.element(find.byType(ServersScreen)));
    await tester.tap(find.byKey(ServersScreen.addManualButtonKey));
    await tester.pumpAndSettle();
    await tester.enterText(
        find.byKey(const ValueKey<String>('manual-uri-input')),
        'vless://bad@example.com:443');
    await tester.tap(find.byKey(const ValueKey<String>('manual-uri-submit')));
    await tester.pumpAndSettle();
    expect(find.textContaining('Неверная ссылка'), findsWidgets);
    await tester.enterText(
        find.byKey(const ValueKey<String>('manual-uri-input')),
        'vless://11111111-2222-4333-8444-555555555555@example.com:443?security=tls');
    await tester.enterText(
        find.byKey(const ValueKey<String>('manual-name-input')), 'My manual');
    await tester.tap(find.byKey(const ValueKey<String>('manual-uri-submit')));
    await tester.pumpAndSettle();
    final manual =
        container.read(serversProvider).servers.where((s) => s.isManual).single;
    expect(find.text('Ручной'), findsWidgets);
    expect(manual.remarks, 'My manual');
    final Finder card = find.ancestor(
        of: find.byKey(ValueKey<String>('manual-delete-${manual.entryId}')),
        matching: find.byType(ServerListCard));
    await tester.tap(find.descendant(
        of: card, matching: find.byTooltip('Добавить в избранное')));
    await tester.pumpAndSettle();
    expect(
        container
            .read(serversProvider)
            .servers
            .firstWhere((s) => s.entryId == manual.entryId)
            .isFavorite,
        isTrue);
    await tester
        .tap(find.byKey(ValueKey<String>('manual-delete-${manual.entryId}')));
    await tester.pumpAndSettle();
    await tester.tap(find.descendant(
        of: find.byType(ConfirmSheet), matching: find.byType(FilledButton)));
    await tester.pumpAndSettle();
    expect(container.read(serversProvider).servers.where((s) => s.isManual),
        isEmpty);
  });
}
