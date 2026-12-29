#pragma once

#include <QString>

class Backend;
class QObject;

QString runInterfaceSelfTest(QObject *rootObject);
int runSelfTest(Backend &backend, QObject *rootObject);
